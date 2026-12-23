package main

// The command line (--help, --version) and the in-app guide (F1).

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// version is set at build time: go build -ldflags="-s -w -X main.version=0.1.0"
var version = "dev"

func versionLine() string {
	return fmt.Sprintf("bonagram %s (%s %s/%s)", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

const usage = `bonagram: Telegram trong terminal.

Cách dùng:
  bonagram              mở app (lần đầu sẽ hỏi api_id, api_hash rồi đăng nhập)
  bonagram --version    in phiên bản
  bonagram --help       in hướng dẫn này

Trong app: F1 mở hướng dẫn phím tắt, Ctrl+Q thoát.
Cấu hình và phiên đăng nhập nằm ở ~/.config/bonagram/. Các tuỳ chọn BONAGRAM_* và
cách lấy api_id, api_hash: xem README.md.
`

// cli handles the command-line arguments. done is true when the program should exit with code instead of
// starting the app.
func cli(args []string, out, errOut io.Writer) (done bool, code int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "-v", "--version", "version":
		fmt.Fprintln(out, versionLine())
		return true, 0
	case "-h", "--help", "help":
		fmt.Fprint(out, usage)
		return true, 0
	}
	fmt.Fprintf(errOut, "bonagram: không hiểu tuỳ chọn %q\n\n%s", args[0], usage)
	return true, 2
}

type helpSection struct {
	head string
	rows [][2]string // key, what it does
}

var helpDoc = []helpSection{
	{"Chat", [][2]string{
		{"Ctrl+K", "Tìm chat (gõ không dấu cũng ra), Enter mở, Esc huỷ"},
		{"", "Gõ từ 3 chữ: thêm người, nhóm tìm trên Telegram,"},
		{"", "và tin nhắn trong mọi chat (Enter: mở đúng tin đó)"},
		{"", "Chat lưu trữ cũng tìm được; có tin mới thì tự hiện lại"},
		{"◷ ✓ ✓✓  @", "Đang gửi, đã gửi, đã đọc; có tin nhắc bạn"},
		{"Ctrl+N / Ctrl+P", "Chat kế tiếp / chat trước"},
		{"Ctrl+G", "Nhảy tới chat có tin chưa đọc"},
		{"Ctrl+T / Ctrl+Y", "Topic kế tiếp / trước (nhóm có topic)"},
		{"Ctrl+Shift+↓ / ↑", "Thư mục chat kế / trước (hoặc click tab)"},
		{"Ctrl+F", "Tìm trong nội dung tin của chat này (Enter tìm/mở)"},
	}},
	{"Gõ và gửi", [][2]string{
		{"Enter", "Gửi tin"},
		{"Alt+Enter, Ctrl+J", "Xuống dòng (dán nhiều dòng cũng giữ nguyên)"},
		{"↑ ↓ Home End", "Lên / xuống dòng, về đầu / cuối dòng"},
		{"Ctrl+U / Ctrl+W", "Xoá tới đầu dòng (hai lần: xoá hết) / xoá từng từ"},
		{"Ctrl+Z", "Hoàn tác"},
		{":tên", "Gợi ý emoji (:haha, :camon): ↑↓ chọn, Tab/Enter chèn"},
		{"Esc", "Huỷ trả lời hoặc sửa tin; cất dòng lỗi"},
		{"Esc lần nữa", "Đóng chat đang mở: tin nhắn khuất khỏi màn hình"},
		{"@ (trong nhóm)", "Gợi ý thành viên: ↑↓ chọn, Tab/Enter/click chèn"},
		{"/ (chat có bot)", "Gợi ý lệnh của bot: ↑↓ chọn, Tab/Enter/click chèn"},
		{"Nút của bot", "Bấm chuột, hoặc chuột phải › Nút của bot"},
		{"Bàn phím của bot", "Trên ô soạn tin; bấm tiêu đề để thu gọn / mở"},
		{"Ctrl+O / nút Tệp", "Mở hộp chọn tệp (chọn được nhiều tệp)"},
		{"Ctrl+V", "Đính kèm ảnh trong clipboard (ảnh chụp màn hình)"},
		{"Kéo thả tệp", "Thả tệp/ảnh vào terminal là đính kèm luôn"},
		{"Ctrl+X", "Huỷ gửi / tải tệp; dừng tin thoại đang phát"},
		{"/file đường-dẫn…", "Đính kèm một hoặc nhiều tệp"},
		{"/position vĩ,kinh", "Gửi vị trí (dán link Google Maps cũng được)"},
		{"Chú thích", "Gõ chú thích rồi Enter để gửi; Esc bỏ đính kèm"},
		{"**đậm** __nghiêng__", "~~gạch~~ ||ẩn|| `code` [chữ](https://…)"},
	}},
	{"Chọn tin (Ctrl+B, hoặc click một tin)", [][2]string{
		{"↑ ↓", "Di chuyển; ↑ ở tin đầu tiên tải thêm tin cũ"},
		{"Space", "Chọn thêm / bỏ một tin; rồi F, C, D làm trên mọi tin"},
		{"Enter / Ctrl+R", "Trả lời tin; ảnh mở, tệp tải vào Downloads (Esc/Q đóng ảnh)"},
		{"Enter ở tin thoại", "Nghe ngay trong app (click cũng được); Ctrl+X dừng"},
		{"S khi xem ảnh", "Lưu ảnh vào Downloads (hoặc chuột phải › Lưu ảnh)"},
		{"+ − ←↑↓→ 0", "Khi xem ảnh: phóng to/thu nhỏ, dời, về vừa khung"},
		{"C", "Chép khối code (bấm lại: khối kế); không có code: cả tin"},
		{"E / D", "Sửa / xoá tin của bạn (xoá: bấm Y để xác nhận)"},
		{"R", "Thả reaction: bấm số 1..7, bấm lại để bỏ"},
		{"F", "Chuyển tiếp: popup, Enter chọn chat, Enter lần nữa gửi"},
		{"O", "Mở link trong tin (nhiều link: bấm tiếp để sang link kế)"},
		{"L", "Chép link trong tin (cả link ẩn sau chữ)"},
		{"M", "Nhảy lên @mention gần nhất"},
		{"Esc", "Thoát chế độ chọn tin"},
	}},
	{"Chuột", [][2]string{
		{"Click", "Mở chat, chọn topic, chọn tin (rồi e/d/r/f/o), [copy] của code"},
		{"Chuột phải vào tin", "Reaction 1 click (hoặc 1…7), trả lời, ghim, xoá…"},
		{"Chuột phải › Bản gốc", "Xem tin trước khi sửa; Giữ mãi: không bị dọn"},
		{"Chuột phải vào chat", "Ghim chat, tắt thông báo, xoá chat / rời nhóm"},
		{"Cuộn", "Cuộn danh sách chat hoặc tin; lên đầu thì tải tin cũ"},
		{"Kéo thanh dọc", "Đổi độ rộng; kéo hẳn sang trái để thu gọn"},
		{"Click dòng Ghim", "Nhảy tới tin ghim (click tiếp: tin ghim cũ hơn)"},
		{"Click trích dẫn", "Nhảy tới tin gốc được trả lời"},
		{"Click bình chọn", "Bỏ phiếu; click lại lựa chọn của mình để rút phiếu"},
		{"Click tên người gửi", "Mở chat riêng với họ (cả trong menu chuột phải)"},
		{"Click link", "Mở link (rê chuột: gạch chân; Cmd+click tuỳ terminal)"},
		{"Kéo chuột", "Bôi đen chữ trong tin: thả chuột là tự chép"},
	}},
	{"Khác", [][2]string{
		{"F1", "Mở / đóng hướng dẫn này"},
		{"Ctrl+L", "Vẽ lại màn hình (khi bị lem, ảnh lệch)"},
		{"Ctrl+Q", "Thoát"},
	}},
}

// helpLines is the guide as styled lines (the same for every window width; long ones are cut when drawn).
func helpLines() []string {
	const keyW = 18
	out := []string{"", "  " + fg(cAccent).Bold(true).Render("bonagram") + fg(cMuted).Render("  "+version+"  ·  hướng dẫn nhanh"), ""}
	for _, s := range helpDoc {
		out = append(out, "  "+fg(cFg).Bold(true).Render(s.head))
		for _, r := range s.rows {
			out = append(out, "    "+fg(cAccent).Render(r[0])+strings.Repeat(" ", max(keyW-ansi.StringWidth(r[0]), 1))+fg(cFg).Render(r[1]))
		}
		out = append(out, "")
	}
	return append(out, "  "+fg(cMuted).Render("Cấu hình, giới hạn và xử lý sự cố: xem README.md"), "")
}

// helpMax is how far the guide can be scrolled in a window of the current height.
func (m *model) helpMax() int { return max(len(helpLines())-max(m.h-1, 1), 0) }

func (m model) helpView() string {
	lines := helpLines()
	rows := max(m.h-1, 0)
	top := min(max(m.helpTop, 0), m.helpMax())
	var b strings.Builder
	for i := 0; i < rows; i++ {
		l := ""
		if top+i < len(lines) {
			l = lines[top+i]
		}
		b.WriteString(paint(l, m.w, cFg, cSurface) + "\n")
	}
	hint := "↑ ↓ cuộn · Esc hoặc F1 đóng"
	b.WriteString(paint("  "+fg(cMuted).Render(hint), m.w, cFg, cBg))
	return b.String()
}
