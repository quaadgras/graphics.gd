package Browser

import (
	"encoding/base64"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"graphics.gd/classdb/ConfirmationDialog"
	"graphics.gd/classdb/FileDialog"
	"graphics.gd/classdb/Node"
	"graphics.gd/classdb/OS"
)

// What pages ask their browser for, where the browser leaves it to the
// program: permissions, files, and somewhere to save downloads.

// asker is a view whose browser asks Go with eventAsk (text is what for:
// askKinds, separated by commas, then the origin asking after a newline,
// if it isn't the page's) or eventFiles (text is "1" if the page takes
// several, then the kinds it accepts after a newline, as an <input>'s
// accept), and is answered once, by the event's id.
type asker interface {
	allow(id int, yes bool)
	// files gives the page the files the user chose, or none.
	files(id int, paths []string)
}

// saver is a view whose browser doesn't save downloads. Its respond takes
// a status of 0 for a request that was one, whose page is to stay.
type saver interface{ saves() }

var askKinds = map[string]string{
	"camera":        "use your camera",
	"microphone":    "use your microphone",
	"screen":        "see your screen",
	"location":      "know your location",
	"notifications": "show notifications",
	"clipboard":     "read your clipboard",
	"midi":          "use your MIDI devices",
	"storage":       "use its data while you visit this page",
}

// asked are the user's answers, by origin and kind, until the program ends.
var asked = map[string]bool{}

// ownPage reports whether address is a page of Serve's, which may use
// anything it asks for: it's the program's own.
func ownPage(address string) bool {
	u, err := url.Parse(address)
	return err == nil && ofOrigin(u)
}

// ask answers a page's request for a permission: yes for Serve's pages,
// else as the user says.
func (b *Instance) ask(id int, text string) {
	v, ok := b.view.(asker)
	if !ok {
		return
	}
	kinds, origin, _ := strings.Cut(text, "\n")
	if origin == "" {
		origin = b.view.url()
	}
	if ownPage(strings.TrimSuffix(origin, "/") + "/") {
		v.allow(id, true)
		return
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		v.allow(id, false)
		return
	}
	key := u.Scheme + "://" + u.Host + " " + kinds
	if yes, ok := asked[key]; ok {
		v.allow(id, yes)
		return
	}
	var wants []string
	for _, kind := range strings.Split(kinds, ",") {
		if text := askKinds[kind]; text != "" {
			wants = append(wants, text)
		}
	}
	if len(wants) == 0 {
		v.allow(id, false) // nothing the user could be told
		return
	}
	d := ConfirmationDialog.New()
	d.SetCancelButtonText("Block")
	d.AsAcceptDialog().SetOkButtonText("Allow").SetDialogText(u.Host + " wants to " + strings.Join(wants, " and ") + ".")
	d.AsWindow().SetTitle(u.Host)
	answer := func(yes bool) {
		asked[key] = yes
		if b.view == view(v.(view)) {
			v.allow(id, yes)
		}
		b.nextDialog(d.AsNode())
	}
	d.AsAcceptDialog().OnConfirmed(func() { answer(true) }).OnCanceled(func() { answer(false) })
	b.showDialog(d.AsNode(), func() {
		d.AsWindow().PopupCentered()
		d.GetCancelButton().AsControl().GrabFocus() // for who is typing as it appears
	})
}

// askFiles has the user choose files for the page.
func (b *Instance) askFiles(id int, text string) {
	v, ok := b.view.(asker)
	if !ok {
		return
	}
	several, accept, _ := strings.Cut(text, "\n")
	d := FileDialog.New()
	d.SetAccess(FileDialog.AccessFilesystem).SetUseNativeDialog(true).SetFileMode(FileDialog.FileModeOpenFile)
	if several == "1" {
		d.SetFileMode(FileDialog.FileModeOpenFiles)
	}
	if dir := OS.GetSystemDir(OS.SystemDirDocuments); dir != "" {
		d.SetCurrentDir(dir)
	}
	if filters := fileFilters(accept); len(filters) > 0 {
		d.SetFilters(filters)
	}
	answer := func(paths []string) {
		if b.view == view(v.(view)) {
			v.files(id, paths)
		}
		b.nextDialog(d.AsNode())
	}
	d.OnFileSelected(func(path string) { answer([]string{path}) }).OnFilesSelected(func(paths []string) { answer(paths) })
	d.AsAcceptDialog().OnCanceled(func() { answer(nil) })
	b.showDialog(d.AsNode(), func() { d.AsWindow().PopupCentered() })
}

// dialog is one of those above, waiting for those before it.
type dialog struct {
	node Node.Instance
	show func()
}

func (b *Instance) showDialog(node Node.Instance, show func()) {
	b.AsNode().AddChild(node)
	b.dialogs = append(b.dialogs, dialog{node, show})
	if len(b.dialogs) == 1 {
		show()
	}
}

func (b *Instance) nextDialog(node Node.Instance) {
	if len(b.dialogs) == 0 || b.dialogs[0].node != node {
		return
	}
	b.dialogs = b.dialogs[1:]
	node.QueueFree()
	if len(b.dialogs) > 0 {
		b.dialogs[0].show()
	}
}

func (b *Instance) closeDialogs() {
	for _, d := range b.dialogs {
		d.node.QueueFree()
	}
	b.dialogs = nil
}

// fileFilters makes a FileDialog's filters of an <input>'s accept: file
// name extensions and media types, separated by commas.
func fileFilters(accept string) []string {
	common := map[string]string{
		"image/*": "*.png,*.jpg,*.jpeg,*.gif,*.webp,*.svg,*.bmp,*.avif,*.heic",
		"audio/*": "*.mp3,*.wav,*.ogg,*.oga,*.opus,*.flac,*.m4a,*.aac",
		"video/*": "*.mp4,*.webm,*.mkv,*.mov,*.avi,*.ogv,*.m4v",
	}
	var names, types []string
	for _, kind := range strings.Split(accept, ",") {
		kind = strings.ToLower(strings.TrimSpace(kind))
		switch {
		case kind == "" || kind == "*/*":
			return nil
		case strings.HasPrefix(kind, "."):
			names = append(names, "*"+kind)
		case common[kind] != "":
			names = append(names, common[kind])
			types = append(types, kind)
		default:
			exts, _ := mime.ExtensionsByType(kind)
			for _, ext := range exts {
				names = append(names, "*"+ext)
			}
			types = append(types, kind)
		}
	}
	if len(names) == 0 {
		return nil
	}
	filter := strings.Join(names, ",") + ";"
	if len(types) > 0 {
		filter += ";" + strings.Join(types, ",")
	}
	return []string{strings.TrimSuffix(filter, ";"), "*;All files"}
}

// downloadDir is where downloads go: the user's own folder for them.
func downloadDir() string {
	if dir := OS.GetSystemDir(OS.SystemDirDownloads); dir != "" {
		return dir
	}
	return OS.GetUserDataDir()
}

// saveDownload writes a download, not over another of the same name.
func saveDownload(dir, name string, data []byte) error {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	if name = strings.TrimLeft(strings.TrimSpace(name), "."); name == "" {
		name = "download"
	}
	ext := filepath.Ext(name)
	for i := 0; ; i++ {
		path := filepath.Join(dir, name)
		if i > 0 {
			path = filepath.Join(dir, strings.TrimSuffix(name, ext)+" ("+strconv.Itoa(i)+")"+ext)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) && i < 10000 {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if e := f.Close(); err == nil {
			err = e
		}
		return err
	}
}

// attachment is the file name of a response that is to be saved, not shown.
func attachment(header http.Header, address string) (name string, ok bool) {
	kind, params, err := mime.ParseMediaType(header.Get("Content-Disposition"))
	if err != nil || kind != "attachment" {
		return "", false
	}
	if params["filename"] != "" {
		return params["filename"], true
	}
	if u, err := url.Parse(address); err == nil {
		return filepath.Base(u.Path), true
	}
	return "download", true
}

// save saves a page's download.
func (b *Instance) save(name string, data []byte) {
	err := saveDownload(downloadDir(), name, data)
	if err != nil { // a phone may keep it to the app's own
		err = saveDownload(OS.GetUserDataDir(), name, data)
	}
	if err != nil {
		b.Failed.Emit("Browser: the download could not be saved: " + err.Error())
	}
}

// saveFrame is a frame with a download of a page's own (a link with a
// download attribute to a blob, data or Serve's address): the Browser's
// key, its name escaped as in a URL, a space, and its data in base64.
const saveFrame = frameMark + "d"

func (b *Instance) saved(text string) {
	rest, ok := strings.CutPrefix(text, b.key)
	name, data, found := strings.Cut(rest, " ")
	if !ok || b.key == "" || !found {
		return
	}
	name, err := url.PathUnescape(name)
	if err != nil {
		return
	}
	body, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return
	}
	b.save(name, body)
}

// printer is a view whose browser does nothing for window.print: the page
// asks Go with a printFrame, the Browser's key after it, and it's printed
// with the system's dialog.
type printer interface{ print() }

const printFrame = frameMark + "p"

func (b *Instance) printed(key string) {
	if v, ok := b.view.(printer); ok && key == b.key && key != "" {
		v.print()
	}
}

func printShim(page pageSetup) string {
	if !page.prints {
		return ""
	}
	return `w.print=function(){toGo("\u0001p"+key)};
`
}

// savesShim is the shim's part for views that don't save downloads. A
// link that isn't in the page, which scripts click to save something,
// has its click taken as it's made.
func savesShim(page pageSetup) string {
	if !page.saves {
		return ""
	}
	return `function saveLink(a){if(!a.hasAttribute("download")||!/^(blob|data):/.test(a.href)&&a.href.indexOf(` + strconv.Quote(serveURL) + `)!==0)return false;
var name=a.getAttribute("download")||(/^(blob|data):/.test(a.href)?"download":decodeURIComponent(new URL(a.href).pathname.split("/").pop()||"download"));
w.fetch(a.href).then(function(r){return r.arrayBuffer()}).then(function(b){var u=new Uint8Array(b),s="";
for(var i=0;i<u.length;i+=32768)s+=String.fromCharCode.apply(null,u.subarray(i,i+32768));toGo("\u0001d"+key+encodeURIComponent(name)+" "+btoa(s))});return true}
w.addEventListener("click",function(e){if(e.defaultPrevented||e.button)return;var a=linkOf(e);if(a&&saveLink(a))e.preventDefault()});
var A=w.HTMLAnchorElement&&w.HTMLAnchorElement.prototype;if(A){var click=A.click,send=A.dispatchEvent;
A.click=function(){if(this.isConnected||!saveLink(this))return click.call(this)};
A.dispatchEvent=function(e){if(e&&e.type==="click"&&!this.isConnected&&saveLink(this))return true;return send.call(this,e)}}
`
}
