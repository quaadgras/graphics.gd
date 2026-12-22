package android.webkit;
public abstract class PermissionRequest {
	public abstract android.net.Uri getOrigin();
	public abstract String[] getResources();
	public abstract void grant(String[] resources);
	public abstract void deny();
}
