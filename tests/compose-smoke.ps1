# Compose end-to-end smoke test. Requirements on the running stack:
#   IDENTITY_DEV_EXPOSE_TOKENS=true  (accounts are verified via the dev token)
#   GATEWAY_AUTH_LIMIT >= 15         (four accounts x register/verify/login in one minute;
#                                     two staff accounts follow later)
# e.g.  $env:IDENTITY_DEV_EXPOSE_TOKENS="true"; $env:GATEWAY_AUTH_LIMIT="60"
#       docker compose up -d --no-deps identity gateway
$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")

$kafkaTopics = @(& docker compose exec -T kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server kafka:9092 --list)
if ($LASTEXITCODE -ne 0) { throw "Could not read Kafka topics" }
$requiredTopics = @(
    "commerce.catalog.v1", "commerce.inventory.v1", "commerce.orders.v1",
    "commerce.checkout.v1", "commerce.payments.v1", "commerce.order-processing.v1",
    "commerce.fulfilment.v1", "commerce.cart.v1", "commerce.pricing.v1",
    "commerce.notifications.v1", "commerce.invoicing.v1", "commerce.reviews.v1",
    "commerce.commissions.v1", "commerce.settlements.v1", "commerce.fraud.v1", "marketplace.sellers.v1",
    "commerce.audit.v1"
)
$missingTopics = @($requiredTopics | Where-Object { $kafkaTopics -notcontains $_ })
if ($missingTopics.Count -gt 0) { throw "Kafka topics are missing: $($missingTopics -join ', ')" }

$gateway = "http://localhost:8080"
$defaultSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$anonymousSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$suffix = [guid]::NewGuid().ToString("N").Substring(0, 12)

function InvokeJson {
    param(
        [string]$Method,
        [string]$Uri,
        [object]$Body,
        [object]$Headers,
        [object]$WebSession
    )
    if ($null -eq $WebSession) { $WebSession = $script:defaultSession }
    $request = [System.Net.HttpWebRequest]::Create($Uri)
    $request.Method = $Method
    $request.ContentType = "application/json"
    $request.CookieContainer = $WebSession.Cookies
    if ($null -ne $Headers) {
        foreach ($name in $Headers.Keys) { $request.Headers[$name] = $Headers[$name] }
    }
    if ($null -ne $Body) {
        $bytes = [System.Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 10))
        $request.ContentLength = $bytes.Length
        $stream = $request.GetRequestStream()
        try { $stream.Write($bytes, 0, $bytes.Length) } finally { $stream.Dispose() }
    }
    try {
        $response = $request.GetResponse()
    } catch {
        $webException = $_.Exception
        while ($null -ne $webException.InnerException) { $webException = $webException.InnerException }
        $response = $webException.Response
        if ($null -eq $response) {
            $script:lastHttpError = $webException.Message
            throw
        }
    }
    $script:lastHttpStatus = [int]$response.StatusCode
    $script:lastHttpError = "status description: $($response.StatusDescription)"
    $reader = New-Object System.IO.StreamReader($response.GetResponseStream())
    try { $content = $reader.ReadToEnd() } finally { $reader.Dispose(); $response.Dispose() }
    if ($script:lastHttpStatus -lt 200 -or $script:lastHttpStatus -ge 300) {
        throw "HTTP $script:lastHttpStatus`: $content"
    }
    if ([string]::IsNullOrWhiteSpace($content)) { return $null }
    return $content | ConvertFrom-Json
}

function NewVerifiedAccount {
    param([string]$Email, [string]$DisplayName, [object]$WebSession)
    $password = "ShopClass!2026-$suffix"
    $register = InvokeJson -Method POST -Uri "$gateway/v1/auth/register" -WebSession $WebSession -Body @{
        email = $Email
        password = $password
        displayName = $DisplayName
    }
    if (-not $register.verificationToken) { throw "Development verification token was not exposed" }
    InvokeJson -Method POST -Uri "$gateway/v1/auth/verify-email" -WebSession $WebSession -Body @{
        token = $register.verificationToken
    } | Out-Null
    InvokeJson -Method POST -Uri "$gateway/v1/auth/login" -WebSession $WebSession -Body @{
        email = $Email
        password = $password
    } | Out-Null
    return InvokeJson -Method GET -Uri "$gateway/v1/auth/me" -WebSession $WebSession
}

function AssertHttpStatus {
    param([scriptblock]$Action, [int]$ExpectedStatus, [string]$Failure)
    $script:lastHttpStatus = $null
    $response = $null
    try {
        $response = & $Action
    } catch {
        if ($null -eq $script:lastHttpStatus -and $null -ne $_.Exception.Response) {
            $script:lastHttpStatus = [int]$_.Exception.Response.StatusCode
        }
    }
    if ($null -ne $script:lastHttpStatus -and [int]$script:lastHttpStatus -eq $ExpectedStatus) { return }
    $details = if ($null -ne $response) { $response | ConvertTo-Json -Compress -Depth 10 } else { "empty response" }
    throw "$Failure (received HTTP $script:lastHttpStatus; response: $details; $script:lastHttpError)"
}

# Orders can only be created from an authoritative quote and a checkout; the
# legacy client-priced POST /v1/orders endpoint no longer exists.
function NewCheckoutOrder {
    param(
        [Parameter(Mandatory = $true)] $Session,
        [Parameter(Mandatory = $true)] [string] $CustomerId,
        [Parameter(Mandatory = $true)] [object[]] $Lines,
        [Parameter(Mandatory = $true)] [string] $PaymentMethod,
        [Parameter(Mandatory = $true)] [string] $Key,
        [Parameter(Mandatory = $true)] [string] $Email
    )
    $quote = InvokeJson -Method POST -Uri "$gateway/v1/quotes" -WebSession $Session -Body @{
        cartId = "cart-$Key"
        customerId = $CustomerId
        currency = "EUR"
        lines = $Lines
    }
    $checkout = InvokeJson -Method POST -Uri "$gateway/v1/checkouts" -WebSession $Session `
        -Headers @{ "Idempotency-Key" = $Key } -Body @{
            customerId = $CustomerId
            quoteId = $quote.id
            paymentMethod = $PaymentMethod
            contact = @{ name = "E2E Customer"; email = $Email; phone = "+38344000000" }
            delivery = @{ address = "Rruga Test"; city = "Prishtine"; postalCode = "10000"; note = "E2E $Key" }
        }
    return WaitFor -Failure "Checkout $Key did not create an order" -Action {
        $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $Session
        $orders | Where-Object { $_.checkoutId -eq $checkout.id } | Select-Object -First 1
    }
}

function WaitFor {
    param([scriptblock]$Action, [string]$Failure, [int]$Attempts = 45)
    for ($attempt = 0; $attempt -lt $Attempts; $attempt++) {
        try {
            $result = & $Action
            if ($null -ne $result) { return $result }
        } catch {}
        Start-Sleep -Seconds 1
    }
    throw $Failure
}

$sellerSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$otherSellerSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$adminSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$customerSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$sellerEmail = "seller-$suffix@shopclass.test"
$otherSellerEmail = "other-seller-$suffix@shopclass.test"
$adminEmail = "admin-$suffix@shopclass.test"
$customerEmail = "customer-$suffix@shopclass.test"

$sellerUser = NewVerifiedAccount $sellerEmail "E2E Seller" $sellerSession
$otherSellerUser = NewVerifiedAccount $otherSellerEmail "E2E Other Seller" $otherSellerSession
$adminUser = NewVerifiedAccount $adminEmail "E2E Admin" $adminSession
$customer = NewVerifiedAccount $customerEmail "E2E Customer" $customerSession

# Local-only test setup: grant the test operator the admin role through Identity's
# database; all requests still travel through the public gateway and its session.
$roleSql = "INSERT INTO user_roles(user_id,role_name) SELECT id,'ADMIN' FROM users WHERE email='$adminEmail' ON CONFLICT DO NOTHING"
& docker compose exec -T identity-db psql -v ON_ERROR_STOP=1 -U identity -d identity -c $roleSql | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Could not grant local test admin role" }

# A prior interrupted smoke run may have left its approved fixtures in Catalog.
$priorSmokeSellers = InvokeJson -Method GET -Uri "$gateway/v1/admin/sellers" -WebSession $adminSession
$priorSmokeSellerIds = @(
    $priorSmokeSellers | Where-Object {
        ($_.legalName -eq "E2E Seller LLC" -and $_.storeName -match '^E2E Store [a-f0-9]{12}$') -or
        ($_.legalName -eq "E2E Other Seller LLC" -and $_.storeName -match '^E2E Other Store [a-f0-9]{12}$')
    } | ForEach-Object { $_.id }
)
foreach ($priorSellerId in $priorSmokeSellerIds) {
    $priorSeller = $priorSmokeSellers | Where-Object { $_.id -eq $priorSellerId } | Select-Object -First 1
    if ($priorSeller.status -eq "APPROVED") {
        InvokeJson -Method POST -Uri "$gateway/v1/admin/sellers/$priorSellerId/suspend" -WebSession $adminSession | Out-Null
    }
}
if ($priorSmokeSellerIds.Count -gt 0) {
    WaitFor -Failure "A prior smoke-test listing remained publicly visible after cleanup" -Action {
        $items = @(InvokeJson -Method GET -Uri "$gateway/v1/products" -WebSession $anonymousSession)
        if (-not ($items | Where-Object { $priorSmokeSellerIds -contains $_.merchantId })) { return $true }
        return $null
    } | Out-Null
}

# The unauthenticated request must not gain identity from caller-supplied headers.
AssertHttpStatus -ExpectedStatus 401 -Failure "Workflow reads should require authentication" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/order-workflows/unknown-order" -WebSession $anonymousSession
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Payment reconciliation should be administrator-only" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/admin/payments/reconciliation" -WebSession $customerSession
}
$paymentReconciliation = InvokeJson -Method GET -Uri "$gateway/v1/admin/payments/reconciliation" -WebSession $adminSession
if ($null -eq $paymentReconciliation.PSObject.Properties["items"]) {
    throw "Payment reconciliation response did not include its item list"
}
foreach ($reconciliationItem in $paymentReconciliation.items) {
    if ($null -ne $reconciliationItem.PSObject.Properties["providerPayload"] -or
        $null -ne $reconciliationItem.PSObject.Properties["customerId"]) {
        throw "Payment reconciliation exposed private payment or customer data"
    }
}

# Apply for and approve two seller accounts through the actual APIs.
$seller = InvokeJson -Method POST -Uri "$gateway/v1/seller/applications" -WebSession $sellerSession -Body @{
    legalName = "E2E Seller LLC"
    storeName = "E2E Store $suffix"
    taxNumber = "810000000"
    businessAddress = "Rruga Test 1, Prishtine"
    contactEmail = "seller-$suffix@example.test"
    termsVersion = "2026-12-11"
}
$otherSeller = InvokeJson -Method POST -Uri "$gateway/v1/seller/applications" -WebSession $otherSellerSession -Body @{
    legalName = "E2E Other Seller LLC"
    storeName = "E2E Other Store $suffix"
    taxNumber = "810000000"
    businessAddress = "Rruga Test 1, Prishtine"
    contactEmail = "seller-$suffix@example.test"
    termsVersion = "2026-12-11"
}
InvokeJson -Method POST -Uri "$gateway/v1/admin/sellers/$($seller.id)/approve" -WebSession $adminSession | Out-Null
InvokeJson -Method POST -Uri "$gateway/v1/admin/sellers/$($otherSeller.id)/approve" -WebSession $adminSession | Out-Null

# An unapproved customer cannot create a listing, even when it supplies forged merchant fields.
AssertHttpStatus -ExpectedStatus 403 -Failure "Non-seller listing creation should be denied" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $customerSession -Body @{
        sku = "forged-$suffix"
        name = "Forged Listing"
        priceMinor = 1000
        currency = "EUR"
        category = "Test"
        merchantId = $seller.id
        merchantName = $seller.storeName
        merchantType = "OWN"
    }
}

# Create a draft. Identity and merchant metadata must come from Sellers, not JSON.
$listing = InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $sellerSession -Body @{
    sku = "e2e-$suffix"
    name = "E2E Product $suffix"
    priceMinor = 1200
    imageUrls = @("https://cdn.example.com/front.jpg", "https://cdn.example.com/back.jpg")
    imageAlts = @("  Front   view ", "")
    currency = "EUR"
    category = "Test"
    merchantId = "attacker-controlled"
    merchantName = "Forged Name"
    merchantType = "OWN"
}
if ($listing.listingStatus -ne "DRAFT" -or $listing.merchantId -ne $seller.id -or
    $listing.merchantName -ne $seller.storeName -or $listing.merchantType -ne "PARTNER") {
    throw "Catalog did not enforce server-derived seller identity and draft state"
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Seller cannot moderate a listing" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/admin/products/$($listing.id)/approve" -WebSession $sellerSession
}

# Sellers cannot edit each other's listings; only the owner can submit for review.
AssertHttpStatus -ExpectedStatus 403 -Failure "Cross-seller listing edit should be denied" -Action {
    InvokeJson -Method PUT -Uri "$gateway/v1/products/$($listing.id)" -WebSession $otherSellerSession -Body @{
        sku = "cross-$suffix"; name = "Cross Seller"; priceMinor = 900; currency = "EUR"; category = "Test"
    }
}
InvokeJson -Method POST -Uri "$gateway/v1/seller/products/$($listing.id)/submit" -WebSession $sellerSession | Out-Null
InvokeJson -Method POST -Uri "$gateway/v1/admin/products/$($listing.id)/approve" -WebSession $adminSession | Out-Null

$published = WaitFor -Failure "Approved listing did not appear in Catalog" -Action {
    $items = InvokeJson -Method GET -Uri "$gateway/v1/products" -WebSession $anonymousSession
    $items | Where-Object { $_.id -eq $listing.id } | Select-Object -First 1
}
if ($published.listingStatus -ne "PUBLISHED") { throw "Listing did not enter PUBLISHED state" }
# Photo descriptions (alt text) line up with the photos; blank ones stay "".
$detail = InvokeJson -Method GET -Uri "$gateway/v1/products/$($listing.id)" -WebSession $anonymousSession
if ($detail.imageAlts.Count -ne 2 -or $detail.imageAlts[0] -ne "Front view" -or $detail.imageAlts[1] -ne "") {
    throw "Photo descriptions were not stored in photo order: $($detail.imageAlts -join '|')"
}
AssertHttpStatus -ExpectedStatus 400 -Failure "A photo description over 150 characters should be refused" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $sellerSession -Body @{
        sku = "alt-$suffix"; name = "Alt"; priceMinor = 900; currency = "EUR"; category = "Test"
        imageUrls = @("https://cdn.example.com/a.jpg"); imageAlts = @("x" * 151)
    }
}
$firstPage = @(InvokeJson -Method GET -Uri "$gateway/v1/products?limit=1&offset=0" -WebSession $anonymousSession)
$secondPage = @(InvokeJson -Method GET -Uri "$gateway/v1/products?limit=1&offset=1" -WebSession $anonymousSession)
if ($firstPage.Count -ne 1 -or $secondPage.Count -ne 1 -or $firstPage[0].id -eq $secondPage[0].id) {
    throw "Catalog pagination did not return distinct bounded pages"
}
$productDetail = InvokeJson -Method GET -Uri "$gateway/v1/products/$($listing.id)" -WebSession $anonymousSession
if ($productDetail.id -ne $listing.id -or $productDetail.listingStatus -ne "PUBLISHED") {
    throw "Direct product lookup did not return the published listing"
}
$webPage = Invoke-WebRequest -UseBasicParsing -Uri "http://localhost:3000/api/products?limit=1&offset=0"
$webPageProducts = @($webPage.Content | ConvertFrom-Json)
if ($webPage.StatusCode -ne 200 -or $webPageProducts.Count -ne 1 -or $webPage.Headers["X-Has-More"] -ne "true") {
    throw "Storefront catalog API did not preserve the bounded page and continuation header"
}
$webProduct = Invoke-WebRequest -UseBasicParsing -Uri "http://localhost:3000/products/$($listing.id)"
if ($webProduct.StatusCode -ne 200) { throw "Storefront product detail route did not render" }
WaitFor -Failure "ProductPublished did not reach Search" -Action {
    $results = InvokeJson -Method GET -Uri "$gateway/v1/search?q=$suffix" -WebSession $anonymousSession
    $results.items | Where-Object { $_.id -eq $listing.id } | Select-Object -First 1
} | Out-Null
$suggestions = InvokeJson -Method GET -Uri "$gateway/v1/search/suggestions?q=$suffix" -WebSession $anonymousSession
if (($suggestions.items | Where-Object { $_.id -eq $listing.id } | Select-Object -First 1).category -ne "Test") {
    throw "Search suggestions did not return the published product category"
}
$filteredSearch = InvokeJson -Method GET -Uri "$gateway/v1/search?q=$suffix&category=Test&merchantId=$($listing.merchantId)&merchantType=PARTNER&currency=EUR&minPrice=1200&maxPrice=1200&sort=price-asc&limit=1" -WebSession $anonymousSession
if ($filteredSearch.total -ne 1 -or $filteredSearch.count -ne 1 -or $filteredSearch.items[0].id -ne $listing.id -or
    $filteredSearch.facets.categories.value -notcontains "Test") {
    throw "Search filters, price sorting, pagination, or facets returned an unexpected result"
}
$storefrontSuggestions = Invoke-WebRequest -UseBasicParsing -Uri "http://localhost:3000/api/search/suggestions?q=$suffix"
$storefrontSearch = Invoke-WebRequest -UseBasicParsing -Uri "http://localhost:3000/api/search?q=$suffix&category=Test&merchantId=$($listing.merchantId)&merchantType=PARTNER&currency=EUR&minPrice=1200&maxPrice=1200&sort=price-asc&limit=1"
$searchPage = Invoke-WebRequest -UseBasicParsing -Uri "http://localhost:3000/search?q=$suffix"
$storefrontSuggestionItems = @((($storefrontSuggestions.Content | ConvertFrom-Json).items) | Where-Object { $_.id -eq $listing.id })
$storefrontSearchPayload = $storefrontSearch.Content | ConvertFrom-Json
$searchPageHasHeading = $searchPage.Content.Contains("Rezultatet")
if ($storefrontSuggestions.StatusCode -ne 200 -or $storefrontSuggestionItems.Count -ne 1 -or
    $storefrontSearch.StatusCode -ne 200 -or $storefrontSearchPayload.items[0].id -ne $listing.id -or
    $searchPage.StatusCode -ne 200 -or -not $searchPageHasHeading) {
    throw "Storefront search routes returned unexpected results (suggestions=$($storefrontSuggestionItems.Count), search=$($storefrontSearch.StatusCode), pageHeading=$searchPageHasHeading)"
}

$secondProduct = InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $sellerSession -Body @{
    sku = "e2e-second-$suffix"; name = "E2E Second Product $suffix"; priceMinor = 900
    currency = "EUR"; category = "Test"
}
InvokeJson -Method POST -Uri "$gateway/v1/seller/products/$($secondProduct.id)/submit" -WebSession $sellerSession | Out-Null
InvokeJson -Method POST -Uri "$gateway/v1/admin/products/$($secondProduct.id)/approve" -WebSession $adminSession | Out-Null
WaitFor -Failure "Second approved product did not reach Search" -Action {
    $results = InvokeJson -Method GET -Uri "$gateway/v1/search?q=$suffix" -WebSession $anonymousSession
    $results.items | Where-Object { $_.id -eq $secondProduct.id } | Select-Object -First 1
} | Out-Null

# Publish a second seller's listing, then suspend its seller and verify the
# catalog removal event also clears derived Search and Pricing projections.
$otherListing = InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $otherSellerSession -Body @{
    sku = "e2e-other-$suffix"; name = "E2E Other Product $suffix"; priceMinor = 800
    currency = "EUR"; category = "Test"
}
InvokeJson -Method POST -Uri "$gateway/v1/seller/products/$($otherListing.id)/submit" -WebSession $otherSellerSession | Out-Null
InvokeJson -Method POST -Uri "$gateway/v1/admin/products/$($otherListing.id)/approve" -WebSession $adminSession | Out-Null
WaitFor -Failure "Second approved listing did not reach Search" -Action {
    $results = InvokeJson -Method GET -Uri "$gateway/v1/search?q=$suffix" -WebSession $anonymousSession
    $results.items | Where-Object { $_.id -eq $otherListing.id } | Select-Object -First 1
} | Out-Null

InvokeJson -Method POST -Uri "$gateway/v1/admin/sellers/$($otherSeller.id)/suspend" -WebSession $adminSession | Out-Null
AssertHttpStatus -ExpectedStatus 403 -Failure "Suspended seller listing creation should be denied" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/products" -WebSession $otherSellerSession -Body @{
        sku = "suspended-$suffix"; name = "Suspended Listing"; priceMinor = 1000; currency = "EUR"; category = "Test"
    }
}
WaitFor -Failure "Suspended seller listing remained publicly visible" -Action {
    $items = InvokeJson -Method GET -Uri "$gateway/v1/products" -WebSession $anonymousSession
    if ($items.id -notcontains $otherListing.id) { return $true }
    return $null
} | Out-Null
WaitFor -Failure "Suspended listing remained in Search" -Action {
    $results = InvokeJson -Method GET -Uri "$gateway/v1/search?q=$suffix" -WebSession $anonymousSession
    if ($results.items.id -notcontains $otherListing.id) { return $true }
    return $null
} | Out-Null
WaitFor -Failure "Suspended listing remained quotable" -Action {
    try {
        InvokeJson -Method POST -Uri "$gateway/v1/quotes" -WebSession $customerSession -Body @{
            cartId = "suspended-listing-check-$suffix"
            customerId = $customer.id
            currency = "EUR"
            lines = @(@{ productId = $otherListing.id; quantity = 1 })
        } | Out-Null
        return $null
    } catch {
        if ([int]$script:lastHttpStatus -eq 422) { return $true }
        throw
    }
} | Out-Null

# Prepare stock for the verified seller product, using the admin-only inventory route.
InvokeJson -Method PUT -Uri "$gateway/v1/stock" -WebSession $adminSession -Body @{
    productId = $listing.id
    availableQuantity = 5
} | Out-Null
InvokeJson -Method PUT -Uri "$gateway/v1/stock" -WebSession $adminSession -Body @{
    productId = $secondProduct.id
    availableQuantity = 5
} | Out-Null

# Customer cart -> authoritative quote -> checkout.
$cart = InvokeJson -Method POST -Uri "$gateway/v1/carts" -WebSession $customerSession -Body @{
    customerId = $customer.id
    currency = "EUR"
}
InvokeJson -Method PUT -Uri "$gateway/v1/carts/$($cart.id)/lines" -WebSession $customerSession -Body @{
    productId = $listing.id
    quantity = 1
} | Out-Null
InvokeJson -Method PUT -Uri "$gateway/v1/carts/$($cart.id)/lines" -WebSession $customerSession -Body @{
    productId = $secondProduct.id
    quantity = 1
} | Out-Null
$checkout = InvokeJson -Method POST -Uri "http://localhost:3000/api/checkout" -WebSession $customerSession `
    -Headers @{ "Idempotency-Key" = [guid]::NewGuid().ToString() } -Body @{
        currency = "EUR"
        paymentMethod = "RAIFFEISEN"
        lines = @(
            @{ productId = $listing.id; quantity = 1 },
            @{ productId = $secondProduct.id; quantity = 1 }
        )
        contact = @{ name = "E2E Customer"; email = $customerEmail; phone = "+38344000000" }
        delivery = @{ address = "Rruga Test"; city = "Prishtine"; postalCode = "10000"; note = "E2E smoke" }
    }

$order = WaitFor -Failure "Checkout event did not create an order" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.status -eq "PENDING_INVENTORY" -or $_.status -eq "PENDING_PAYMENT" } |
        Select-Object -First 1
}
$paymentReadyOrder = WaitFor -Failure "Inventory reservation did not advance order to payment" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $order.id -and $_.status -eq "PENDING_PAYMENT" } | Select-Object -First 1
}

# Sign and submit a simulated provider capture; downstream consumers remain event-driven.
$secret = (& docker compose exec -T payments printenv PAYMENT_WEBHOOK_SECRET).Trim()
if ($LASTEXITCODE -ne 0 -or -not $secret) { throw "Could not read development webhook secret from Payments" }
$providerReference = "e2e-provider-$suffix"
$hmac = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
$signature = [BitConverter]::ToString($hmac.ComputeHash([Text.Encoding]::UTF8.GetBytes("$($order.id).$providerReference"))).Replace("-", "").ToLowerInvariant()
$hmac.Dispose()
$capture = WaitFor -Failure "Payment service did not create a pending payment" -Action {
    try {
        InvokeJson -Method POST -Uri "$gateway/v1/provider-webhooks/captured" -WebSession $anonymousSession `
            -Headers @{ "X-Provider-Signature" = $signature } -Body @{
                orderId = $paymentReadyOrder.id
                providerReference = $providerReference
            }
    } catch {
        if ([int]$script:lastHttpStatus -eq 404) { return $null }
        throw
    }
}
InvokeJson -Method POST -Uri "$gateway/v1/provider-webhooks/captured" -WebSession $anonymousSession `
    -Headers @{ "X-Provider-Signature" = $signature } -Body @{
        orderId = $paymentReadyOrder.id
        providerReference = $providerReference
    } | Out-Null

$conflictingReference = "$providerReference-conflict"
$conflictingHmac = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
$conflictingSignature = [BitConverter]::ToString($conflictingHmac.ComputeHash(
    [Text.Encoding]::UTF8.GetBytes("$($order.id).$conflictingReference"))).Replace("-", "").ToLowerInvariant()
$conflictingHmac.Dispose()
AssertHttpStatus -ExpectedStatus 409 -Failure "Conflicting payment capture reference must be rejected" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/provider-webhooks/captured" -WebSession $anonymousSession `
        -Headers @{ "X-Provider-Signature" = $conflictingSignature } -Body @{
            orderId = $paymentReadyOrder.id
            providerReference = $conflictingReference
        }
}

$paidOrder = WaitFor -Failure "Payment and inventory confirmation did not mark the order paid" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $order.id -and $_.status -eq "PAID" } | Select-Object -First 1
}

# A high-risk basket waits for an administrator decision before Payments sees it.
InvokeJson -Method PUT -Uri "$gateway/v1/stock" -WebSession $adminSession -Body @{
    productId = $listing.id
    availableQuantity = 20
} | Out-Null
$reviewOrder = NewCheckoutOrder -Session $customerSession -CustomerId $customer.id -PaymentMethod "COD" `
    -Key "fraud-review-allow-$suffix" -Email $customerEmail -Lines @(@{ productId = $listing.id; quantity = 10 })
$reviewOrderId = $reviewOrder.id
$reviewOrder = WaitFor -Failure "High-quantity order was not held for fraud review" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $reviewOrderId -and $_.status -eq "PENDING_FRAUD_REVIEW" } |
        Select-Object -First 1
}
AssertHttpStatus -ExpectedStatus 401 -Failure "Fraud cases must require an authenticated administrator" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/admin/fraud/cases" -WebSession $anonymousSession
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Customers must not read fraud cases" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/admin/fraud/cases" -WebSession $customerSession
}
$reviewCases = WaitFor -Failure "Fraud review case was not queued" -Action {
    $queue = InvokeJson -Method GET -Uri "$gateway/v1/admin/fraud/cases" -WebSession $adminSession
    $queue.items | Where-Object { $_.orderId -eq $reviewOrder.id } | Select-Object -First 1
}
InvokeJson -Method POST -Uri "$gateway/v1/admin/fraud/cases/$($reviewOrder.id)/decision" `
    -WebSession $adminSession -Body @{ decision = "ALLOW"; note = "E2E approved review" } | Out-Null
$reviewOrder = WaitFor -Failure "Approved fraud review did not confirm the cash-on-delivery order" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $reviewOrder.id -and $_.status -eq "CONFIRMED" } |
        Select-Object -First 1
}
$paymentReady = WaitFor -Failure "Approved fraud review did not authorize the cash-on-delivery payment" -Action {
    $paymentStatus = (& docker compose exec -T payments-db psql -U payments -d payments -Atqc `
        "SELECT status FROM payments WHERE order_id='$($reviewOrder.id)'").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read payment state after fraud approval" }
    if ($paymentStatus -eq "AUTHORIZED") { return $paymentStatus }
    return $null
}

# Denial fails the order and releases its inventory without creating a payment.
InvokeJson -Method PUT -Uri "$gateway/v1/stock" -WebSession $adminSession -Body @{
    productId = $secondProduct.id
    availableQuantity = 20
} | Out-Null
$deniedOrder = NewCheckoutOrder -Session $customerSession -CustomerId $customer.id -PaymentMethod "COD" `
    -Key "fraud-review-deny-$suffix" -Email $customerEmail -Lines @(@{ productId = $secondProduct.id; quantity = 10 })
$deniedOrderId = $deniedOrder.id
$deniedOrder = WaitFor -Failure "Second high-quantity order was not held for fraud review" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $deniedOrderId -and $_.status -eq "PENDING_FRAUD_REVIEW" } |
        Select-Object -First 1
}
InvokeJson -Method POST -Uri "$gateway/v1/admin/fraud/cases/$($deniedOrder.id)/decision" `
    -WebSession $adminSession -Body @{ decision = "DENY"; note = "E2E rejected review" } | Out-Null
$deniedOrder = WaitFor -Failure "Denied fraud review did not fail the order" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $deniedOrder.id -and $_.status -eq "FAILED" } | Select-Object -First 1
}
$releasedDeniedOrder = WaitFor -Failure "Denied fraud review did not release its stock reservation" -Action {
    $released = (& docker compose exec -T inventory-db psql -U inventory -d inventory -Atqc `
        "SELECT count(*) FROM reservations WHERE order_id='$($deniedOrder.id)' AND status='RELEASED'").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read denied order reservation state" }
    if ([int]$released -gt 0) { return $released }
    return $null
}
$deniedPaymentCount = (& docker compose exec -T payments-db psql -U payments -d payments -Atqc `
    "SELECT count(*) FROM payments WHERE order_id='$($deniedOrder.id)'").Trim()
if ($LASTEXITCODE -ne 0 -or [int]$deniedPaymentCount -ne 0) {
    throw "Denied fraud review must not create a payment"
}

$fulfilment = WaitFor -Failure "Paid order did not make fulfilment ready" -Action {
    $shipment = InvokeJson -Method GET -Uri "$gateway/v1/fulfilments/$($order.id)" -WebSession $customerSession
    if ($shipment.status -eq "READY") { return $shipment }
    return $null
}
AssertHttpStatus -ExpectedStatus 401 -Failure "Return requests must require an authenticated customer" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/returns" -WebSession $anonymousSession
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Return moderation must be administrator-only" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/admin/returns" -WebSession $customerSession
}
AssertHttpStatus -ExpectedStatus 409 -Failure "An order cannot be returned before delivery" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
        orderId = $order.id
        reason = "DAMAGED"
    }
}
foreach ($fulfilmentStatus in @("DISPATCHED", "IN_TRANSIT", "DELIVERED")) {
    InvokeJson -Method PATCH -Uri "$gateway/v1/fulfilments/$($order.id)/status" -WebSession $adminSession -Body @{
        status = $fulfilmentStatus
    } | Out-Null
}
AssertHttpStatus -ExpectedStatus 404 -Failure "Another customer must not request a return for this order" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $otherSellerSession -Body @{
        orderId = $order.id
        reason = "DAMAGED"
    }
}
$returnRequest = InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
    orderId = $order.id
    reason = "DAMAGED"
    details = "Package arrived damaged"
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Customer must not moderate a return request" -Action {
    InvokeJson -Method PATCH -Uri "$gateway/v1/admin/returns/$($returnRequest.id)" -WebSession $customerSession -Body @{
        status = "APPROVED"
        note = "forged approval"
    }
}
AssertHttpStatus -ExpectedStatus 409 -Failure "Duplicate active return requests must be rejected" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
        orderId = $order.id
        reason = "DAMAGED"
    }
}
AssertHttpStatus -ExpectedStatus 400 -Failure "Return rejection must include a customer-facing note" -Action {
    InvokeJson -Method PATCH -Uri "$gateway/v1/admin/returns/$($returnRequest.id)" -WebSession $adminSession -Body @{
        status = "REJECTED"
    }
}
$rejectedReturn = InvokeJson -Method PATCH -Uri "$gateway/v1/admin/returns/$($returnRequest.id)" -WebSession $adminSession -Body @{
    status = "REJECTED"
    note = "Please include a photo of the damaged item."
}
if ($rejectedReturn.status -ne "REJECTED" -or $rejectedReturn.decidedBy -ne $adminUser.id) {
    throw "Return rejection did not persist its moderation state and actor"
}
$secondReturn = InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
    orderId = $order.id
    reason = "DAMAGED"
    details = "Photo attached to support case"
}
$approvedReturn = InvokeJson -Method PATCH -Uri "$gateway/v1/admin/returns/$($secondReturn.id)" -WebSession $adminSession -Body @{
    status = "APPROVED"
    note = "Return instructions will be sent separately."
}
if ($approvedReturn.status -ne "APPROVED") { throw "Admin could not approve the return request" }
$customerReturns = InvokeJson -Method GET -Uri "$gateway/v1/returns" -WebSession $customerSession
if (@($customerReturns).Count -ne 2 -or $customerReturns[0].status -ne "APPROVED") {
    throw "Customer return history did not include both moderation outcomes"
}
$otherCustomerReturns = InvokeJson -Method GET -Uri "$gateway/v1/returns" -WebSession $otherSellerSession
if (@($otherCustomerReturns).Count -ne 0) { throw "Return history exposed another customer's requests" }
$invoice = WaitFor -Failure "Paid order invoice was not issued" -Action {
    $invoices = InvokeJson -Method GET -Uri "$gateway/v1/invoices" -WebSession $customerSession
    $invoices | Where-Object { $_.orderId -eq $order.id -and $_.status -eq "ISSUED" } | Select-Object -First 1
}
AssertHttpStatus -ExpectedStatus 403 -Failure "Customer refund submission must be denied" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/admin/payments/$($order.id)/refund" -WebSession $customerSession -Headers @{ "Idempotency-Key" = "customer-refund-$suffix" } -Body @{
        amountMinor = 100
        reason = "unauthorized test"
    }
}
AssertHttpStatus -ExpectedStatus 400 -Failure "Admin refund must require an idempotency key" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/admin/payments/$($order.id)/refund" -WebSession $adminSession -Body @{
        amountMinor = 100
        reason = "smoke test"
    }
}
# Capture confirms the holds; dispatch (done above) then commits them as FULFILLED.
$confirmedReservations = WaitFor -Failure "Dispatch did not commit the confirmed inventory reservations" -Action {
    $count = (& docker compose exec -T inventory-db psql -At -U inventory -d inventory -c `
        "SELECT count(*) FROM reservations WHERE order_id='$($order.id)' AND status='FULFILLED'").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read inventory reservation state" }
    if ([int]$count -eq 2) { return $count }
    return $null
}

# Exercise order-level compensation: a multi-line reservation expires as a
# whole, and a provider capture arriving afterward is queued for reconciliation.
$expiryCart = InvokeJson -Method POST -Uri "$gateway/v1/carts" -WebSession $customerSession -Body @{
    customerId = $customer.id
    currency = "EUR"
}
foreach ($productId in @($listing.id, $secondProduct.id)) {
    InvokeJson -Method PUT -Uri "$gateway/v1/carts/$($expiryCart.id)/lines" -WebSession $customerSession -Body @{
        productId = $productId
        quantity = 2
    } | Out-Null
}
$expiryQuote = WaitFor -Failure "Multi-line expiry cart did not receive a quote" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/quotes" -WebSession $customerSession -Body @{
        cartId = $expiryCart.id
        customerId = $customer.id
        currency = "EUR"
        lines = @(
            @{ productId = $listing.id; quantity = 2 },
            @{ productId = $secondProduct.id; quantity = 2 }
        )
    }
}
$expiryCheckout = InvokeJson -Method POST -Uri "$gateway/v1/checkouts" -WebSession $customerSession `
    -Headers @{ "Idempotency-Key" = "e2e-expiry-$suffix" } -Body @{
        customerId = $customer.id
        quoteId = $expiryQuote.id
        paymentMethod = "RAIFFEISEN"
        contact = @{ name = "E2E Customer"; email = $customerEmail; phone = "+38344000000" }
        delivery = @{ address = "Rruga Test"; city = "Prishtine"; postalCode = "10000"; note = "E2E expiry" }
    }
$expiryOrder = WaitFor -Failure "Expiry checkout did not create an order" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.checkoutId -eq $expiryCheckout.id } | Select-Object -First 1
}
$expiryOrderId = $expiryOrder.id
$expiryPaymentReady = WaitFor -Failure "Expiry order did not reserve all inventory" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $expiryOrderId -and $_.status -eq "PENDING_PAYMENT" } | Select-Object -First 1
}
$stockBeforeExpiry = (& docker compose exec -T inventory-db psql -At -U inventory -d inventory -c `
    "SELECT sum(available_quantity) FROM stock WHERE product_id IN ('$($listing.id)','$($secondProduct.id)')").Trim()
if ($LASTEXITCODE -ne 0) { throw "Could not read stock before reservation expiry" }
$expiredRows = & docker compose exec -T inventory-db psql -v ON_ERROR_STOP=1 -U inventory -d inventory -c `
    "UPDATE reservations SET expires_at=now()-interval '1 minute' WHERE order_id='$($expiryOrder.id)' AND status='ACTIVE'"
if ($LASTEXITCODE -ne 0) { throw "Could not expire the test reservation rows" }
$failedExpiryOrder = WaitFor -Attempts 90 -Failure "Expired reservation did not fail the whole order" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $expiryOrder.id -and $_.status -eq "FAILED" } | Select-Object -First 1
}
$closedPayment = WaitFor -Attempts 45 -Failure "Payments did not close the failed order" -Action {
    $state = (& docker compose exec -T payments-db psql -At -U payments -d payments -c `
        "SELECT status||':'||order_closed FROM payments WHERE order_id='$($expiryOrder.id)'").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read payment closure state" }
    if ($state -eq "FAILED:true") { return $state }
    return $null
}
$expiryState = (& docker compose exec -T inventory-db psql -At -U inventory -d inventory -c `
    "SELECT count(*)||':'||count(DISTINCT product_id)||':'||count(*) FILTER (WHERE status='EXPIRED') FROM reservations WHERE order_id='$($expiryOrder.id)'")
if ($LASTEXITCODE -ne 0 -or $expiryState.Trim() -ne "2:2:2") {
    throw "Multi-line reservation was not expired atomically: $($expiryState.Trim())"
}
$stockAfterExpiry = (& docker compose exec -T inventory-db psql -At -U inventory -d inventory -c `
    "SELECT sum(available_quantity) FROM stock WHERE product_id IN ('$($listing.id)','$($secondProduct.id)')").Trim()
if ($LASTEXITCODE -ne 0 -or [int]$stockAfterExpiry -ne ([int]$stockBeforeExpiry + 4)) {
    throw "Expired order did not release all reserved stock"
}
$expiryProviderReference = "e2e-late-provider-$suffix"
$expiryHmac = [System.Security.Cryptography.HMACSHA256]::new([Text.Encoding]::UTF8.GetBytes($secret))
$expirySignature = [BitConverter]::ToString($expiryHmac.ComputeHash(
    [Text.Encoding]::UTF8.GetBytes("$($expiryOrder.id).$expiryProviderReference"))).Replace("-", "").ToLowerInvariant()
$expiryHmac.Dispose()
$lateCapture = WaitFor -Failure "Late capture was not accepted for compensation" -Action {
    try {
        InvokeJson -Method POST -Uri "$gateway/v1/provider-webhooks/captured" -WebSession $anonymousSession `
            -Headers @{ "X-Provider-Signature" = $expirySignature } -Body @{
                orderId = $expiryOrder.id
                providerReference = $expiryProviderReference
            }
    } catch {
        if ([int]$script:lastHttpStatus -eq 404) { return $null }
        throw
    }
}
$refundRequestedOrder = WaitFor -Failure "Late capture did not request compensation" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $expiryOrder.id -and $_.status -eq "REFUND_REQUESTED" } | Select-Object -First 1
}
$compensationWorkflow = WaitFor -Failure "Order workflow did not expose refund reconciliation state" -Action {
    $workflow = InvokeJson -Method GET -Uri "$gateway/v1/order-workflows/$($expiryOrder.id)" -WebSession $customerSession
    if ($workflow.status -eq "REFUND_REQUIRED") { return $workflow }
    return $null
}
$refundReconciliation = WaitFor -Failure "Late capture was not exposed in admin reconciliation" -Action {
    $queue = InvokeJson -Method GET -Uri "$gateway/v1/admin/payments/reconciliation" -WebSession $adminSession
    $queue.items | Where-Object { $_.orderId -eq $expiryOrder.id -and $_.providerState -eq "REFUND_REQUIRED" } | Select-Object -First 1
}
$closedShipment = WaitFor -Failure "Late capture left fulfilment work actionable" -Action {
    $shipment = InvokeJson -Method GET -Uri "$gateway/v1/fulfilments/$($expiryOrder.id)" -WebSession $customerSession
    if ($shipment.status -eq "CANCELLED") { return $shipment }
    return $null
}
$expiryInvoices = InvokeJson -Method GET -Uri "$gateway/v1/invoices" -WebSession $customerSession
if (@($expiryInvoices | Where-Object { $_.orderId -eq $expiryOrder.id -and $_.status -eq "ISSUED" }).Count -ne 0) {
    throw "Late capture issued an invoice before order compensation"
}

AssertHttpStatus -ExpectedStatus 404 -Failure "Another customer must not read an order workflow" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/order-workflows/$($order.id)" -WebSession $otherSellerSession
}

# Removed attack surface: client-priced orders and anonymous reservations.
AssertHttpStatus -ExpectedStatus 405 -Failure "Client-priced order placement must not exist" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/orders" -WebSession $customerSession -Body @{
        customerId = $customer.id; productId = $listing.id; quantity = 1; totalMinor = 1; currency = "EUR"
    }
}
AssertHttpStatus -ExpectedStatus 404 -Failure "Anonymous inventory reservation must not be routable" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/reservations" -WebSession $anonymousSession -Body @{
        orderId = "forged-$suffix"; productId = $listing.id; quantity = 1
    }
}

# Cash on delivery: confirmed without any provider webhook, shipped, and paid
# (with invoice and seller accrual) only when the courier delivers.
InvokeJson -Method PUT -Uri "$gateway/v1/stock" -WebSession $adminSession -Body @{
    productId = $listing.id
    availableQuantity = 20
} | Out-Null
$codOrder = NewCheckoutOrder -Session $customerSession -CustomerId $customer.id -PaymentMethod "COD" `
    -Key "e2e-cod-$suffix" -Email $customerEmail -Lines @(@{ productId = $listing.id; quantity = 1 })
# This customer already placed several orders this hour, so the velocity rule
# holds the order for review; approve it as an operator would.
$codHeld = WaitFor -Failure "COD order was neither confirmed nor held for review" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $codOrder.id -and ($_.status -eq "CONFIRMED" -or $_.status -eq "PENDING_FRAUD_REVIEW") } |
        Select-Object -First 1
}
if ($codHeld.status -eq "PENDING_FRAUD_REVIEW") {
    WaitFor -Failure "COD fraud case was not queued" -Action {
        $queue = InvokeJson -Method GET -Uri "$gateway/v1/admin/fraud/cases" -WebSession $adminSession
        $queue.items | Where-Object { $_.orderId -eq $codOrder.id } | Select-Object -First 1
    } | Out-Null
    InvokeJson -Method POST -Uri "$gateway/v1/admin/fraud/cases/$($codOrder.id)/decision" `
        -WebSession $adminSession -Body @{ decision = "ALLOW"; note = "E2E COD velocity review" } | Out-Null
}
$codOrder = WaitFor -Failure "COD order was not confirmed" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $codOrder.id -and $_.status -eq "CONFIRMED" } | Select-Object -First 1
}
$codShipment = WaitFor -Failure "Confirmed COD order was not released for dispatch" -Action {
    $shipment = InvokeJson -Method GET -Uri "$gateway/v1/fulfilments/$($codOrder.id)" -WebSession $customerSession
    if ($shipment.status -eq "READY") { return $shipment }
    return $null
}
$codPendingCommission = (& docker compose exec -T commissions-db psql -At -U commissions -d commissions -c `
    "SELECT string_agg(state, ',') FROM commission_entries WHERE order_id='$($codOrder.id)'").Trim()
if ($LASTEXITCODE -ne 0 -or $codPendingCommission -ne "AWAITING_PAYMENT") {
    throw "Unpaid COD order must not accrue seller commission (state: $codPendingCommission)"
}
foreach ($fulfilmentStatus in @("DISPATCHED", "DELIVERED")) {
    InvokeJson -Method PATCH -Uri "$gateway/v1/fulfilments/$($codOrder.id)/status" -WebSession $adminSession -Body @{
        status = $fulfilmentStatus
    } | Out-Null
}
$codPaid = WaitFor -Failure "Delivered COD order was not marked paid" -Action {
    $orders = InvokeJson -Method GET -Uri "$gateway/v1/orders" -WebSession $customerSession
    $orders | Where-Object { $_.id -eq $codOrder.id -and $_.status -eq "PAID" } | Select-Object -First 1
}
$codInvoice = WaitFor -Failure "Delivered COD order did not issue an invoice" -Action {
    $invoices = InvokeJson -Method GET -Uri "$gateway/v1/invoices" -WebSession $customerSession
    $invoices | Where-Object { $_.orderId -eq $codOrder.id -and $_.status -eq "ISSUED" } | Select-Object -First 1
}
$codAccrual = WaitFor -Failure "Paid COD order did not accrue seller commission as pending" -Action {
    $entry = (& docker compose exec -T commissions-db psql -At -U commissions -d commissions -c `
        "SELECT id||':'||state FROM commission_entries WHERE order_id='$($codOrder.id)'").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read commission state" }
    $entryId, $entryState = $entry -split ":", 2
    if ($entryState -ne "ACCRUED") { return $null }
    $pending = (& docker compose exec -T settlements-db psql -At -U settlements -d settlements -c `
        "SELECT count(*) FROM pending_releases WHERE entry_id='$entryId' AND released_at IS NULL").Trim()
    if ($LASTEXITCODE -ne 0) { throw "Could not read settlement state" }
    if ([int]$pending -eq 1) { return $entryState }
    return $null
}
Write-Host "COD lifecycle verified: confirmed -> ready -> delivered -> paid -> invoiced -> accrued (pending)."

# Payouts. Local-only test setup: release the COD earnings now instead of after
# the hold, as the role grant above does for staff; the release itself is the
# service's own minute loop.
$codEntryId = (& docker compose exec -T commissions-db psql -At -U commissions -d commissions -c `
    "SELECT id FROM commission_entries WHERE order_id='$($codOrder.id)'").Trim()
if ($LASTEXITCODE -ne 0 -or -not $codEntryId) { throw "Could not read the COD commission entry" }
& docker compose exec -T settlements-db psql -v ON_ERROR_STOP=1 -U settlements -d settlements -c `
    "UPDATE pending_releases SET release_at=now() WHERE entry_id='$codEntryId' AND released_at IS NULL" | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Could not release the test earnings early" }
$availableMinor = WaitFor -Attempts 90 -Failure "Released COD earnings did not become available to pay out" -Action {
    $earnings = InvokeJson -Method GET -Uri "$gateway/v1/seller/earnings" -WebSession $sellerSession
    $eur = $earnings.balances | Where-Object { $_.currency -eq "EUR" -and $_.availableMinor -gt 0 } | Select-Object -First 1
    if ($eur) { return [int64]$eur.availableMinor }
    return $null
}
# The same request sent twice (a double click, a retry) creates one payout.
$payoutKey = "e2e-payout-$suffix"
$payoutBody = @{ sellerId = $seller.id; amountMinor = $availableMinor; currency = "EUR" }
$payout = InvokeJson -Method POST -Uri "$gateway/v1/admin/payouts" -WebSession $adminSession `
    -Headers @{ "Idempotency-Key" = $payoutKey } -Body $payoutBody
$repeated = InvokeJson -Method POST -Uri "$gateway/v1/admin/payouts" -WebSession $adminSession `
    -Headers @{ "Idempotency-Key" = $payoutKey } -Body $payoutBody
if ($repeated.id -ne $payout.id) { throw "A repeated payout request created a second payout" }
$payoutBatches = (& docker compose exec -T settlements-db psql -At -U settlements -d settlements -c `
    "SELECT count(*) FROM payout_batches WHERE seller_id='$($seller.id)'").Trim()
if ($LASTEXITCODE -ne 0 -or $payoutBatches -ne "1") { throw "Expected one payout batch for the seller, found $payoutBatches" }
$bankReference = "E2E-BANK-$suffix"
$paidPayout = InvokeJson -Method POST -Uri "$gateway/v1/admin/payouts/$($payout.id)/paid" -WebSession $adminSession -Body @{
    bankReference = $bankReference
}
if ($paidPayout.status -ne "PAID") { throw "The payout was not marked paid (status: $($paidPayout.status))" }
$earningsAfterPayout = InvokeJson -Method GET -Uri "$gateway/v1/seller/earnings" -WebSession $sellerSession
if (-not ($earningsAfterPayout.payouts | Where-Object { $_.id -eq $payout.id -and $_.status -eq "PAID" -and $_.bankReference -eq $bankReference })) {
    throw "The seller's earnings do not show the paid payout with its bank reference"
}

# A cash order is refunded by bank transfer, so its return needs an account:
# refused without one, stored with one, and shown back only by its last digits.
AssertHttpStatus -ExpectedStatus 400 -Failure "A cash-order return without a refund IBAN should be refused" -Action {
    InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
        orderId = $codOrder.id; reason = "CHANGED_MIND"; details = "E2E return without an account"
    }
}
$codReturn = InvokeJson -Method POST -Uri "$gateway/v1/returns" -WebSession $customerSession -Body @{
    orderId = $codOrder.id; reason = "CHANGED_MIND"; details = "E2E return"
    refundIban = "xk05 1212 0123 4567 8906"; refundAccountHolder = "E2E Customer"
}
if ($codReturn.refundIbanLast4 -ne "8906" -or $null -ne $codReturn.PSObject.Properties["refundIban"]) {
    throw "A shopper's return must show only the last four digits of the refund IBAN"
}
InvokeJson -Method PATCH -Uri "$gateway/v1/admin/returns/$($codReturn.id)" -WebSession $adminSession -Body @{
    status = "APPROVED"; note = "E2E return approved"
} | Out-Null

# Every staff action above is in the activity log, with the operator who did it.
foreach ($logged in @(
    @{ action = "return.approve"; targetId = $codReturn.id },
    @{ action = "payout.create"; targetId = $payout.id },
    @{ action = "payout.paid"; targetId = $payout.id }
)) {
    WaitFor -Failure "The activity log is missing $($logged.action) for $($logged.targetId)" -Action {
        $page = InvokeJson -Method GET -Uri "$gateway/v1/admin/audit?action=$($logged.action)&targetId=$($logged.targetId)" -WebSession $adminSession
        $page.items | Where-Object { $_.action -eq $logged.action -and $_.targetId -eq $logged.targetId -and $_.actorId -eq $adminUser.id } |
            Select-Object -First 1
    } | Out-Null
}

# Staff roles: finance can list payouts; support cannot.
$financeSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$supportSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$financeEmail = "finance-$suffix@shopclass.test"
$supportEmail = "support-$suffix@shopclass.test"
NewVerifiedAccount $financeEmail "E2E Finance" $financeSession | Out-Null
NewVerifiedAccount $supportEmail "E2E Support" $supportSession | Out-Null
$staffRoleSql = "INSERT INTO user_roles(user_id,role_name) SELECT id,'FINANCE_AGENT' FROM users WHERE email='$financeEmail' ON CONFLICT DO NOTHING; " +
    "INSERT INTO user_roles(user_id,role_name) SELECT id,'SUPPORT_AGENT' FROM users WHERE email='$supportEmail' ON CONFLICT DO NOTHING"
& docker compose exec -T identity-db psql -v ON_ERROR_STOP=1 -U identity -d identity -c $staffRoleSql | Out-Null
if ($LASTEXITCODE -ne 0) { throw "Could not grant local test staff roles" }
$financePayouts = InvokeJson -Method GET -Uri "$gateway/v1/admin/payouts" -WebSession $financeSession
if ($null -eq $financePayouts) { throw "A finance agent could not list payouts" }
AssertHttpStatus -ExpectedStatus 403 -Failure "A support agent should not see payouts" -Action {
    InvokeJson -Method GET -Uri "$gateway/v1/admin/payouts" -WebSession $supportSession
}
Write-Host "Returns, payouts, activity log and staff roles verified."

InvokeJson -Method POST -Uri "$gateway/v1/admin/sellers/$($seller.id)/suspend" -WebSession $adminSession | Out-Null
WaitFor -Failure "Smoke-test listings remained publicly visible after cleanup" -Action {
    $items = InvokeJson -Method GET -Uri "$gateway/v1/products" -WebSession $anonymousSession
    if ($items.id -notcontains $listing.id -and $items.id -notcontains $secondProduct.id) { return $true }
    return $null
} | Out-Null

Write-Output "Compose smoke passed: seller=$($seller.id) listing=$($listing.id) checkout=$($checkout.id) order=$($paidOrder.id) fulfilment=$($fulfilment.id) invoice=$($invoice.id)"
