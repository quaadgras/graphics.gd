package android.webkit;
public interface WebResourceRequest {
	boolean isForMainFrame();
	android.net.Uri getUrl();
	String getMethod();
	java.util.Map<String, String> getRequestHeaders();
}
