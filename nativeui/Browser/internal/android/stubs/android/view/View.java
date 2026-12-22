package android.view;
public class View {
	public static final int VISIBLE = 0x00000000;
	public static final int INVISIBLE = 0x00000004;
	public final int getWidth() { return 0; }
	public void getLocationInWindow(int[] location) {}
	public void setVisibility(int visibility) {}
	public void setLayoutParams(ViewGroup.LayoutParams params) {}
	public void setBackgroundColor(int color) {}
	public boolean postDelayed(Runnable action, long delayMillis) { return true; }
	public boolean post(Runnable action) { return true; }
	public boolean dispatchTouchEvent(MotionEvent event) { return false; }
}
