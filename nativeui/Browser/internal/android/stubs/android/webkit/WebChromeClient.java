package android.webkit;
public class WebChromeClient {
	public void onReceivedTitle(WebView view, String title) {}
	public boolean onCreateWindow(WebView view, boolean isDialog, boolean isUserGesture, android.os.Message resultMsg) { return false; }
	public void onPermissionRequest(PermissionRequest request) {}
	public void onGeolocationPermissionsShowPrompt(String origin, GeolocationPermissions.Callback callback) {}
	public boolean onShowFileChooser(WebView view, ValueCallback<android.net.Uri[]> callback, FileChooserParams params) { return false; }
	public static abstract class FileChooserParams {
		public static final int MODE_OPEN_MULTIPLE = 1;
		public abstract int getMode();
		public abstract String[] getAcceptTypes();
	}
	public interface CustomViewCallback {
		void onCustomViewHidden();
	}
	public void onShowCustomView(android.view.View view, CustomViewCallback callback) {}
	public void onHideCustomView() {}
	public void onProgressChanged(WebView view, int newProgress) {}
}
