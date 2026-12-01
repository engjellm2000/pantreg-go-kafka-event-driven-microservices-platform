import SwiftUI

struct StoreProduct: Identifiable, Codable {
    let id: String
    let name: String
    let priceMinor: Int64
    let currency: String
    let merchantName: String
    let merchantType: String
}

struct MarketplaceView: View {
    @State private var products: [StoreProduct] = []
    @State private var isLoading = false
    @State private var errorMessage: String?

    var body: some View {
        List(products) { product in
            VStack(alignment: .leading, spacing: 6) {
                Text(product.name).font(.headline)
                Text("\(product.merchantName) · \(product.currency) \(Double(product.priceMinor) / 100, specifier: "%.2f")")
                    .foregroundStyle(.secondary)
            }
        }
        .navigationTitle("ShopClass")
        .overlay {
            if isLoading { ProgressView("Po ngarkohet…") }
            if products.isEmpty && !isLoading {
                ContentUnavailableView("Nuk ka produkte", systemImage: "bag", description: Text(errorMessage ?? "Po prisni katalogun."))
            }
        }
        .task { await loadProducts() }
    }

    private func loadProducts() async {
        isLoading = true
        defer { isLoading = false }
        guard let url = URL(string: "https://api.shopclass.local/v1/products") else { return }
        do {
            var request = URLRequest(url: url)
            request.timeoutInterval = 15
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let http = response as? HTTPURLResponse, http.statusCode == 200 else {
                errorMessage = "Shërbimi i produkteve nuk është i disponueshëm."
                return
            }
            products = try JSONDecoder().decode([StoreProduct].self, from: data)
        } catch {
            errorMessage = "Nuk u ngarkuan produktet."
        }
    }
}
