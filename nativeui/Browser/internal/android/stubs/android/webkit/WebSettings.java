package android.webkit;
public abstract class WebSettings {
	public abstract void setJavaScriptEnabled(boolean flag);
	public abstract void setDomStorageEnabled(boolean flag);
	public abstract void setUseWideViewPort(boolean use);
	public abstract void setLoadWithOverviewMode(boolean overview);
	public abstract void setSupportZoom(boolean support);
	public abstract void setBuiltInZoomControls(boolean enabled);
	public abstract void setDisplayZoomControls(boolean enabled);
	public abstract void setAllowFileAccess(boolean allow);
	public abstract void setSupportMultipleWindows(boolean support);
}
