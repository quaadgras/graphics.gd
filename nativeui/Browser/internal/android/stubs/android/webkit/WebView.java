package android.webkit;
public class WebView extends android.view.ViewGroup {
	public class WebViewTransport {
		public void setWebView(WebView webview) {}
	}
	public WebView(android.content.Context context) {}
	public WebSettings getSettings() { return null; }
	public void setWebViewClient(WebViewClient client) {}
	public void setWebChromeClient(WebChromeClient client) {}
	public void setDownloadListener(DownloadListener listener) {}
	public android.print.PrintDocumentAdapter createPrintDocumentAdapter(String name) { return null; }
	public void loadUrl(String url) {}
	public boolean canGoBack() { return false; }
	public void goBack() {}
	public boolean canGoForward() { return false; }
	public void goForward() {}
	public void reload() {}
	public void stopLoading() {}
	public void destroy() {}
	public String getTitle() { return null; }
	public void addJavascriptInterface(Object object, String name) {}
	public void evaluateJavascript(String script, ValueCallback<String> callback) {}
	public float getScale() { return 1; }
}
