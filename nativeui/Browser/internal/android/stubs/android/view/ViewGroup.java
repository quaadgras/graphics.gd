package android.view;
public abstract class ViewGroup extends View {
	public int getChildCount() { return 0; }
	public View getChildAt(int index) { return null; }
	public void addView(View child, LayoutParams params) {}
	public void removeView(View view) {}
	public static class LayoutParams {
		public int width, height;
		public LayoutParams(int width, int height) {}
	}
	public static class MarginLayoutParams extends LayoutParams {
		public int leftMargin, topMargin, rightMargin, bottomMargin;
		public MarginLayoutParams(int width, int height) { super(width, height); }
	}
}
