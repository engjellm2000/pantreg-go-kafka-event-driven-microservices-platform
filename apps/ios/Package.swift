// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ShopClass",
    platforms: [.iOS(.v17)],
    products: [.library(name: "ShopClass", targets: ["ShopClass"])],
    targets: [
        .target(name: "ShopClass", path: "Sources/ShopClass")
    ]
)
