package graphics.gd.browser;

import android.app.Activity;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.net.Uri;
import android.os.Message;
import android.print.PrintAttributes;
import android.print.PrintManager;
import android.util.Base64;
import android.util.Log;
import android.view.MotionEvent;
import android.view.SurfaceView;
import android.view.View;
import android.view.ViewGroup;
import android.webkit.DownloadListener;
import android.webkit.GeolocationPermissions;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.RenderProcessGoneDetail;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.atomic.AtomicInteger;

/**
 * Android WebViews over Godot's surface, for graphics.gd/nativeui/Browser.
 *
 * Godot's Java bridge can only call classes of the app's own class loader,
 * and this class is loaded from memory by another, so start returns a
 * Proxy of a JDK interface that takes and returns a String,
 * NamespaceContext.getNamespaceURI, and every operation is a line of
 * tab-separated fields: the operation, the page and its arguments.
 *
 * Godot calls from its own thread; WebViews may only be used on the UI
 * thread, so operations are posted there, and the pages' state is kept
 * for the Go side to poll once a frame.
 *
 * Fields that may hold any text (scripts, messages, results) are escaped:
 * backslash, tab and newline as \\, \t and \n.
 */
public final class Browser implements InvocationHandler {
	private static final String TAG = "graphics.gd";
	private static final int CONTENT = 0x01020002; // android.R.id.content

	private final Activity activity;
	private final ConcurrentHashMap<Integer, Page> pages = new ConcurrentHashMap<>();
	private final ConcurrentLinkedQueue<String> events = new ConcurrentLinkedQueue<>();
	private final AtomicInteger ids = new AtomicInteger();

	/**
	 * SERVE is the root of the Go program's own origin (Browser.Serve):
	 * its requests wait, on WebView's thread, for Go's answer.
	 */
	private static final String SERVE = "https://app.localhost/";
	private final ConcurrentHashMap<Integer, Request> requests = new ConcurrentHashMap<>();
	private final AtomicInteger requestIds = new AtomicInteger();
	/** Request bodies, which WebView doesn't give its interceptor: the
	 * pages' fetch sends them first, by the key in its X-Gd-Body header. */
	private final ConcurrentHashMap<String, byte[]> bodies = new ConcurrentHashMap<>();
	/** Those of forms, with their types, by their addresses. */
	private final ConcurrentHashMap<String, Object[]> forms = new ConcurrentHashMap<>();

	/** What pages asked for, waiting for Go's answer. */
	private final ConcurrentHashMap<Integer, Ask> asks = new ConcurrentHashMap<>();

	private interface Ask {
		void answer(String[] paths); // null: no
	}

	private void ask(int page, String kind, String text, Ask ask) {
		int id = requestIds.incrementAndGet();
		asks.put(id, ask);
		events.add(kind + "\t" + page + "\t" + id + "\t" + escape(text));
	}

	/**
	 * permitted has the user let the app itself use what a page may, if it
	 * can't yet, and runs then with whether it can.
	 */
	private void permitted(final String[] names, final View view, final Ask then) {
		boolean all = true;
		for (String n : names) all &= activity.checkSelfPermission(n) == PackageManager.PERMISSION_GRANTED;
		if (all) {
			then.answer(names);
			return;
		}
		activity.requestPermissions(names, 0x6764);
		view.postDelayed(new Runnable() { // Godot gets the result: wait for the prompt to go
			public void run() {
				if (!activity.hasWindowFocus()) {
					view.postDelayed(this, 200);
					return;
				}
				boolean all = true;
				for (String n : names) all &= activity.checkSelfPermission(n) == PackageManager.PERMISSION_GRANTED;
				then.answer(all ? names : null);
			}
		}, 700);
	}

	private static final class Request {
		final int page;
		final CountDownLatch done = new CountDownLatch(1);
		volatile WebResourceResponse response;

		Request(int page) {
			this.page = page;
		}
	}

	private Browser(Activity activity) {
		this.activity = activity;
	}

	public static Object start(Activity activity) {
		return Proxy.newProxyInstance(activity.getClassLoader(),
				new Class<?>[] {javax.xml.namespace.NamespaceContext.class}, new Browser(activity));
	}

	@Override
	public Object invoke(Object proxy, Method method, Object[] args) {
		switch (method.getName()) {
			case "getNamespaceURI":
				try {
					return handle((String) args[0]);
				} catch (RuntimeException e) {
					Log.i(TAG, "Browser: " + e);
					return "";
				}
			case "hashCode":
				return System.identityHashCode(proxy);
			case "equals":
				return proxy == args[0];
			case "toString":
				return "graphics.gd Browser";
		}
		return null;
	}

	private static String clean(String s) {
		return s == null ? "" : s.replace('\t', ' ').replace('\n', ' ');
	}

	private void event(int id, String kind, String text) {
		events.add("E\t" + id + "\t" + kind + "\t" + clean(text));
	}

	static String escape(String s) {
		if (s == null) return "";
		StringBuilder b = new StringBuilder(s.length());
		for (int i = 0; i < s.length(); i++) {
			char c = s.charAt(i);
			switch (c) {
				case '\\': b.append("\\\\"); break;
				case '\t': b.append("\\t"); break;
				case '\n': b.append("\\n"); break;
				default: b.append(c);
			}
		}
		return b.toString();
	}

	static String unescape(String s) {
		StringBuilder b = new StringBuilder(s.length());
		for (int i = 0; i < s.length(); i++) {
			char c = s.charAt(i);
			if (c == '\\' && i + 1 < s.length()) {
				char n = s.charAt(++i);
				b.append(n == 't' ? '\t' : n == 'n' ? '\n' : n);
			} else {
				b.append(c);
			}
		}
		return b.toString();
	}

	private String handle(String line) {
		final String[] f = line.split("\t", -1);
		if (f[0].equals("new")) {
			final Page page = new Page(ids.incrementAndGet(), f.length > 1 ? unescape(f[1]) : "");
			pages.put(page.id, page);
			ui(page, new Runnable() {
				public void run() {
					page.create();
				}
			});
			return String.valueOf(page.id);
		}
		if (f[0].equals("poll")) {
			StringBuilder out = new StringBuilder();
			for (String e; (e = events.poll()) != null; ) out.append(e).append('\n');
			for (Page page : pages.values()) {
				out.append("S\t").append(page.id).append('\t').append(clean(page.url)).append('\t')
						.append(clean(page.title)).append('\t').append(page.loading ? '1' : '0').append('\n');
			}
			return out.toString();
		}
		if (f[0].equals("respond")) {
			Request r = requests.remove(Integer.parseInt(f[2]));
			if (r != null) {
				r.response = response(Integer.parseInt(f[3]), unescape(f[4]), f[5], unescape(f[6]));
				r.done.countDown();
			}
			return "";
		}
		final Page page = pages.get(Integer.parseInt(f[1]));
		if (page == null) return "";
		if (f[0].equals("allow") || f[0].equals("files")) {
			final Ask ask = asks.remove(Integer.parseInt(f[2]));
			final String text = unescape(f[3]);
			final boolean no = f[0].equals("allow") ? !text.equals("1") : text.isEmpty();
			if (ask != null) ui(page, new Runnable() {
				public void run() {
					ask.answer(no ? null : text.split("\n"));
				}
			});
			return "";
		}
		switch (f[0]) {
			case "load":
				page.url = f[2];
				page.loading = true;
				ui(page, new Runnable() {
					public void run() {
						page.view.loadUrl(f[2]);
					}
				});
				break;
			case "place":
				final int x = Integer.parseInt(f[2]), y = Integer.parseInt(f[3]);
				final int w = Integer.parseInt(f[4]), h = Integer.parseInt(f[5]), width = Integer.parseInt(f[6]);
				ui(page, new Runnable() {
					public void run() {
						page.place(x, y, w, h, width);
					}
				});
				break;
			case "show":
				final boolean on = f[2].equals("1");
				ui(page, new Runnable() {
					public void run() {
						page.view.setVisibility(on ? View.VISIBLE : View.INVISIBLE);
					}
				});
				break;
			case "back":
				ui(page, new Runnable() {
					public void run() {
						if (page.view.canGoBack()) page.view.goBack();
					}
				});
				break;
			case "forward":
				ui(page, new Runnable() {
					public void run() {
						if (page.view.canGoForward()) page.view.goForward();
					}
				});
				break;
			case "print":
				ui(page, new Runnable() {
					public void run() {
						String name = page.title.isEmpty() ? "page" : page.title;
						PrintManager printing = (PrintManager) activity.getSystemService("print");
						if (printing != null) printing.print(name, page.view.createPrintDocumentAdapter(name), new PrintAttributes.Builder().build());
					}
				});
				break;
			case "reload":
				ui(page, new Runnable() {
					public void run() {
						page.view.reload();
					}
				});
				break;
			case "stop":
				ui(page, new Runnable() {
					public void run() {
						page.view.stopLoading();
					}
				});
				break;
			case "eval":
				final int eid = Integer.parseInt(f[2]);
				final String script = unescape(f[3]);
				ui(page, new Runnable() {
					public void run() {
						page.view.evaluateJavascript(script, eid == 0 ? null : new ValueCallback<String>() {
							public void onReceiveValue(String value) {
								events.add("R\t" + page.id + "\t" + eid + "\t" + escape(value));
							}
						});
					}
				});
				break;
			case "clear":
				final boolean clear = f[2].equals("1");
				ui(page, new Runnable() {
					public void run() {
						page.clear = clear;
						page.view.setBackgroundColor(clear ? 0 : 0xffffffff);
					}
				});
				break;
			case "hits":
				page.setHits(f[2]);
				break;
			case "close":
				pages.remove(page.id);
				for (Map.Entry<Integer, Request> e : requests.entrySet()) {
					if (e.getValue().page == page.id && requests.remove(e.getKey()) != null) e.getValue().done.countDown();
				}
				ui(page, new Runnable() {
					public void run() {
						page.destroy();
					}
				});
				break;
		}
		return "";
	}

	// WebView skips to the start of the range a request asked for, but
	// the body of a 206 starts there already: skip counts off the bytes
	// before it, and available counts them too, so WebView sees the whole
	// file. Nothing extra is sent.
	private static final class Ranged extends ByteArrayInputStream {
		private long pending; // bytes before the body, counted off by skip

		Ranged(byte[] data, long pending) {
			super(data);
			this.pending = pending;
		}

		@Override public synchronized long skip(long n) {
			if (n <= 0) return 0;
			long taken = Math.min(n, pending);
			pending -= taken;
			return taken + (n > taken ? super.skip(n - taken) : 0);
		}

		@Override public synchronized int available() {
			return (int) Math.min(Integer.MAX_VALUE, pending + super.available());
		}
	}

	// rangeStart is where a 206's body starts in the file, from its
	// Content-Range, or 0 if there is none to read.
	private static long rangeStart(int status, Map<String, String> headers) {
		if (status != 206) return 0;
		String range = null;
		for (Map.Entry<String, String> e : headers.entrySet()) {
			if (e.getKey().equalsIgnoreCase("Content-Range")) { range = e.getValue(); break; }
		}
		if (range == null || !range.startsWith("bytes ")) return 0;
		int dash = range.indexOf('-', 6);
		if (dash < 0) return 0;
		try {
			long start = Long.parseLong(range.substring(6, dash).trim());
			return start < 0 ? 0 : start;
		} catch (NumberFormatException e) {
			return 0;
		}
	}

	/**
	 * response makes Go's answer one that WebView takes: it refuses
	 * redirects, so these become a page that goes to their Location.
	 */
	private static WebResourceResponse response(int status, String header, String body, String reason) {
		Map<String, String> headers = new HashMap<>();
		String mime = "application/octet-stream", encoding = null;
		for (String line : header.split("\n")) {
			int colon = line.indexOf(':');
			if (colon <= 0) continue;
			String name = line.substring(0, colon).trim(), value = line.substring(colon + 1).trim();
			if (name.equalsIgnoreCase("Content-Type")) {
				String[] parts = value.split(";");
				mime = parts[0].trim();
				for (int i = 1; i < parts.length; i++) {
					String p = parts[i].trim();
					if (p.toLowerCase().startsWith("charset=")) encoding = p.substring(8).replace("\"", "");
				}
			}
			String old = headers.get(name);
			headers.put(name, old == null ? value : old + ", " + value);
		}
		byte[] data = body.isEmpty() ? new byte[0] : Base64.decode(body, Base64.DEFAULT);
		if (status >= 300 && status < 400) {
			String location = "";
			for (Map.Entry<String, String> e : headers.entrySet()) {
				if (e.getKey().equalsIgnoreCase("Location")) location = e.getValue();
			}
			String to = location.replace("&", "&amp;").replace("\"", "&quot;").replace("<", "&lt;");
			data = ("<!doctype html><meta http-equiv=refresh content=\"0;url=" + to + "\">").getBytes();
			mime = "text/html";
			encoding = "utf-8";
			status = 200;
			reason = "OK";
			headers.clear();
		}
		if (status < 100 || status > 599) status = 500;
		if (reason.isEmpty()) reason = "Status";
		return new WebResourceResponse(mime, encoding, status, reason, headers, new Ranged(data, rangeStart(status, headers)));
	}

	/** ui runs r on the UI thread, once the page's view exists. */
	private void ui(final Page page, final Runnable r) {
		activity.runOnUiThread(new Runnable() {
			public void run() {
				if (page.view == null && page.created) return; // destroyed
				try {
					r.run();
				} catch (RuntimeException e) {
					Log.i(TAG, "Browser: " + e);
					event(page.id, "failed", e.toString());
				}
			}
		});
	}

	private final class Page {
		final int id;
		final String shim; // defines gd in each page
		WebView view;
		final Chrome chrome = new Chrome();
		WebView popup; // a new window of the page's, until it has an address
		boolean created;
		volatile String url = "", title = "";
		volatile boolean loading, failed;
		int left = -1, top = -1, width = -1, height = -1;
		// A transparent page leaves the touches outside its elements to the
		// views under it, Godot's: hits are x, y, w, h in CSS pixels, or
		// null where all of the page takes them.
		volatile boolean clear;
		volatile int[] hits;

		void setHits(String text) {
			if (text.equals("all")) {
				hits = null;
				return;
			}
			String[] f = text.isEmpty() ? new String[0] : text.split(",");
			int[] h = new int[f.length - f.length % 4];
			for (int i = 0; i < h.length; i++) h[i] = Integer.parseInt(f[i]);
			hits = h;
		}

		boolean hit(WebView v, float x, float y) {
			int[] h = hits;
			if (!clear || h == null) return true;
			float scale = v.getScale(); // view pixels per CSS pixel
			if (scale <= 0) scale = 1;
			x /= scale;
			y /= scale;
			for (int i = 0; i + 3 < h.length; i += 4) {
				if (x >= h[i] && y >= h[i + 1] && x < h[i] + h[i + 2] && y < h[i + 1] + h[i + 3]) return true;
			}
			return false;
		}

		Page(int id, String shim) {
			this.id = id;
			this.shim = shim;
		}

		/** Bridge is window.gdbrowser in the pages, which gd sends with. */
		public final class Bridge {
			@JavascriptInterface
			public void postMessage(String data) {
				events.add("M\t" + id + "\t" + escape(data));
			}

			@JavascriptInterface
			public void putBody(String key, String base64) {
				if (bodies.size() < 256) bodies.put(key, Base64.decode(base64, Base64.DEFAULT));
			}

			@JavascriptInterface
			public void putForm(String url, String type, String base64) {
				if (forms.size() < 256) forms.put(url, new Object[] {type, Base64.decode(base64, Base64.DEFAULT)});
			}
		}

		/**
		 * addShim defines gd in the page: Android has no way to run a script
		 * before a page's own, so this is done as soon, and as often, as it
		 * can be; the shim does nothing once gd is defined.
		 */
		void addShim(WebView v) {
			if (!shim.isEmpty()) v.evaluateJavascript(shim, null);
		}

		void create() {
			created = true;
			view = new WebView(activity) {
				@Override
				public boolean dispatchTouchEvent(MotionEvent e) {
					// Declining the touch as it starts gives the whole gesture
					// to the view under this one.
					if (e.getActionMasked() == MotionEvent.ACTION_DOWN && !hit(this, e.getX(), e.getY())) return false;
					return super.dispatchTouchEvent(e);
				}
			};
			WebSettings settings = view.getSettings();
			settings.setJavaScriptEnabled(true);
			settings.setDomStorageEnabled(true);
			settings.setUseWideViewPort(true);
			settings.setLoadWithOverviewMode(true);
			settings.setSupportZoom(true);
			settings.setBuiltInZoomControls(true);
			settings.setDisplayZoomControls(false);
			// file:// pages load, as on the other platforms (Android 11
			// stopped allowing them by default). Their scripts still can't
			// read other files: that's setAllowFileAccessFromFileURLs.
			settings.setAllowFileAccess(true);
			// Or a link to a new window would load in this one. Those that
			// the user didn't ask for aren't opened, by default.
			settings.setSupportMultipleWindows(true);
			view.setWebViewClient(new Client());
			view.setWebChromeClient(chrome);
			// The pages' own downloads are sent to Go; the rest are the
			// default browser's to get.
			view.setDownloadListener(new DownloadListener() {
				@Override
				public void onDownloadStart(String u, String agent, String disposition, String type, long length) {
					if (!u.startsWith(SERVE)) events.add("W\t" + id + "\t" + escape(u));
				}
			});
			view.addJavascriptInterface(new Bridge(), "gdbrowser");
			view.setVisibility(View.INVISIBLE);
			// Added after Godot's surface, so it's drawn above it.
			content().addView(view, new FrameLayout.LayoutParams(1, 1));
		}

		ViewGroup content() {
			return (ViewGroup) activity.findViewById(CONTENT);
		}

		/** place puts the page at Godot's pixels, which are its surface's. */
		void place(int x, int y, int w, int h, int godotWidth) {
			ViewGroup content = content();
			SurfaceView surface = findSurface(content);
			float scale = 1;
			int ox = 0, oy = 0;
			if (surface != null && godotWidth > 0 && surface.getWidth() > 0) {
				scale = (float) surface.getWidth() / godotWidth;
				int[] a = new int[2], b = new int[2];
				surface.getLocationInWindow(a);
				content.getLocationInWindow(b);
				ox = a[0] - b[0];
				oy = a[1] - b[1];
			}
			int l = Math.round(ox + x * scale), t = Math.round(oy + y * scale);
			int r = Math.round(ox + (x + w) * scale), bottom = Math.round(oy + (y + h) * scale);
			int nw = Math.max(1, r - l), nh = Math.max(1, bottom - t);
			if (l == left && t == top && nw == width && nh == height) return;
			left = l;
			top = t;
			width = nw;
			height = nh;
			FrameLayout.LayoutParams params = new FrameLayout.LayoutParams(nw, nh);
			params.leftMargin = l;
			params.topMargin = t;
			view.setLayoutParams(params);
		}

		void destroy() {
			if (view == null) return;
			closePopup();
			chrome.onHideCustomView();
			WebView v = view;
			view = null;
			ViewGroup content = content();
			if (content != null) content.removeView(v);
			v.stopLoading();
			v.destroy();
		}

		void closePopup() {
			if (popup != null) popup.destroy();
			popup = null;
		}

		private final class Client extends WebViewClient {
			@Override
			public void onPageStarted(WebView v, String u, Bitmap favicon) {
				url = u;
				loading = true;
				failed = false;
				addShim(v);
			}

			@Override
			public void onPageFinished(WebView v, String u) {
				url = u;
				title = v.getTitle();
				addShim(v);
				if (loading) {
					loading = false;
					if (!failed) event(id, "finished", "");
				}
			}

			@Override
			public void doUpdateVisitedHistory(WebView v, String u, boolean reload) {
				url = u;
			}

			@Override
			public void onReceivedError(WebView v, WebResourceRequest request, WebResourceError error) {
				if (!request.isForMainFrame()) return;
				String text = String.valueOf(error.getDescription());
				if (text.contains("ERR_ABORTED")) return; // another load replaced it
				failed = true;
				event(id, "failed", text.startsWith("net::") ? text.substring(5) : text);
			}

			@Override
			public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest request) {
				String u = request.getUrl().toString();
				if (!u.startsWith(SERVE)) return null;
				StringBuilder header = new StringBuilder();
				byte[] body = null;
				Object[] form = null;
				if (request.isForMainFrame() && request.getMethod().equals("POST")) {
					form = forms.remove(u);
					if (form != null) {
						body = (byte[]) form[1];
						header.append("X-Gd-Body: 1\nContent-Type: ").append(form[0]).append('\n');
					}
				}
				for (Map.Entry<String, String> e : request.getRequestHeaders().entrySet()) {
					if (e.getKey().equalsIgnoreCase("X-Gd-Body")) {
						body = bodies.remove(e.getValue());
						if (body == null) continue;
					}
					if (form != null && e.getKey().equalsIgnoreCase("Content-Type")) continue;
					header.append(e.getKey()).append(": ").append(e.getValue()).append('\n');
				}
				int rid = requestIds.incrementAndGet();
				Request r = new Request(id);
				requests.put(rid, r);
				events.add("Q\t" + id + "\t" + rid + "\t" + escape(request.getMethod()) + "\t" + escape(u) + "\t" + escape(header.toString())
						+ "\t" + (body == null ? "" : Base64.encodeToString(body, Base64.NO_WRAP)));
				try {
					if (!r.done.await(120, TimeUnit.SECONDS)) requests.remove(rid);
				} catch (InterruptedException e) {
					requests.remove(rid);
				}
				return r.response; // null: no answer, the page sees an error
			}

			@Override
			public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail detail) {
				// The app would be killed if this returned false.
				event(id, "failed", "the page's process ended");
				pages.remove(id);
				destroy();
				return true;
			}
		}

		private final class Chrome extends WebChromeClient {
			private View full; // an element shown over the whole app
			private CustomViewCallback fullDone;

			@Override
			public void onShowCustomView(View v, CustomViewCallback callback) {
				if (full != null) onHideCustomView();
				full = v;
				fullDone = callback;
				content().addView(v, new FrameLayout.LayoutParams(-1, -1)); // MATCH_PARENT
			}

			@Override
			public void onHideCustomView() {
				if (full == null) return;
				content().removeView(full);
				full = null;
				fullDone.onCustomViewHidden();
			}

			@Override
			public void onPermissionRequest(final PermissionRequest request) {
				String kinds = "";
				final java.util.ArrayList<String> names = new java.util.ArrayList<>(), resources = new java.util.ArrayList<>();
				for (String r : request.getResources()) {
					if (r.equals("android.webkit.resource.VIDEO_CAPTURE")) {
						kinds += ",camera";
						names.add("android.permission.CAMERA");
					} else if (r.equals("android.webkit.resource.AUDIO_CAPTURE")) {
						kinds += ",microphone";
						names.add("android.permission.RECORD_AUDIO");
					} else if (r.equals("android.webkit.resource.MIDI_SYSEX")) {
						kinds += ",midi";
					} else {
						continue;
					}
					resources.add(r);
				}
				if (resources.isEmpty()) {
					request.deny();
					return;
				}
				ask(id, "A", kinds.substring(1) + "\n" + request.getOrigin(), new Ask() {
					public void answer(String[] yes) {
						if (yes == null) {
							request.deny();
							return;
						}
						permitted(names.toArray(new String[0]), view, new Ask() {
							public void answer(String[] yes) {
								if (yes == null) request.deny();
								else request.grant(resources.toArray(new String[0]));
							}
						});
					}
				});
			}

			@Override
			public void onGeolocationPermissionsShowPrompt(final String origin, final GeolocationPermissions.Callback callback) {
				ask(id, "A", "location\n" + origin, new Ask() {
					public void answer(String[] yes) {
						if (yes == null) {
							callback.invoke(origin, false, false);
							return;
						}
						permitted(new String[] {"android.permission.ACCESS_FINE_LOCATION"}, view, new Ask() {
							public void answer(String[] yes) {
								callback.invoke(origin, yes != null, false);
							}
						});
					}
				});
			}

			@Override
			public boolean onShowFileChooser(WebView v, final ValueCallback<Uri[]> callback, FileChooserParams params) {
				StringBuilder accept = new StringBuilder(params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE ? "1\n" : "0\n");
				String[] types = params.getAcceptTypes();
				for (int i = 0; types != null && i < types.length; i++) accept.append(i > 0 ? "," : "").append(types[i]);
				ask(id, "F", accept.toString(), new Ask() {
					public void answer(String[] paths) {
						if (paths == null) {
							callback.onReceiveValue(null);
							return;
						}
						Uri[] uris = new Uri[paths.length];
						for (int i = 0; i < paths.length; i++) {
							uris[i] = paths[i].startsWith("content:") ? Uri.parse(paths[i]) : Uri.fromFile(new File(paths[i]));
						}
						callback.onReceiveValue(uris);
					}
				});
				return true;
			}

			@Override
			public void onReceivedTitle(WebView v, String t) {
				title = t;
			}

			/** A new window is only made to learn its address, which Go
			 * opens elsewhere: it never loads. */
			@Override
			public boolean onCreateWindow(WebView v, boolean dialog, boolean byUser, Message result) {
				if (!byUser) return false;
				closePopup();
				final WebView w = popup = new WebView(activity);
				w.setWebViewClient(new WebViewClient() {
					@Override
					public boolean shouldOverrideUrlLoading(WebView wv, WebResourceRequest request) {
						if (popup != w) return true;
						events.add("W\t" + id + "\t" + escape(request.getUrl().toString()));
						w.post(new Runnable() { // not while it's calling
							public void run() {
								if (popup == w) closePopup();
							}
						});
						return true;
					}
				});
				((WebView.WebViewTransport) result.obj).setWebView(w);
				result.sendToTarget();
				return true;
			}

			@Override
			public void onProgressChanged(WebView v, int progress) {
				addShim(v);
			}
		}
	}

	private static SurfaceView findSurface(View v) {
		if (v instanceof SurfaceView) return (SurfaceView) v;
		if (v instanceof ViewGroup) {
			ViewGroup g = (ViewGroup) v;
			for (int i = 0; i < g.getChildCount(); i++) {
				SurfaceView s = findSurface(g.getChildAt(i));
				if (s != null) return s;
			}
		}
		return null;
	}
}
