import SwiftUI
import WebKit

@main
struct CassFrApp: App {
    var body: some Scene {
        WindowGroup {
            ContentView()
        }
    }
}

struct ContentView: View {
    var body: some View {
        VStack(spacing: 0) {
            Text("CassFr")
                .font(.largeTitle.bold())
                .padding()

            CassFrWebView()
        }
        .background(Color(.systemBackground))
    }
}

struct CassFrWebView: UIViewRepresentable {
    func makeUIView(context: Context) -> WKWebView {
        let webView = WKWebView()
        webView.load(URLRequest(url: URL(string: "http://127.0.0.1:8080/ui")!))
        return webView
    }

    func updateUIView(_ webView: WKWebView, context: Context) {}
}
