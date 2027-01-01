# Nhật ký thay đổi

English: [CHANGELOG.md](CHANGELOG.md)

## Chưa phát hành

- Video giới thiệu 48 giây ở đầu README (`scripts/video.sh`, dựng từ dữ liệu mẫu).
- Thông báo react trong chat riêng không còn lặp tên ("Minh Anh thả ♥ vào: …"); trong nhóm là "Nhóm · Bình thả ♥ vào: …", giống thông báo tin nhắn.
- `Ctrl+N` / `Ctrl+P` chỉ để liếc qua chat: chat chỉ được đánh dấu đã đọc nếu bạn ở lại 1,5 giây (trước đây lướt qua chat nào là chat đó thành đã đọc, cả trên điện thoại).
- Mở chat có tin chưa đọc thì bắt đầu ở vạch *Tin chưa đọc* trên tin đầu tiên chưa đọc, không nhảy xuống cuối.
- Tin tới trong lúc bạn đang đọc phía trên thì hiện *↓ 3 tin mới bên dưới* trên ô soạn tin (bấm vào để xuống).
- Danh sách chat hiện ngay khi tải xong 100 chat đầu, phần còn lại (và topic của forum) tải tiếp sau. Chat đang tải thì báo *Đang tải tin nhắn…*, và trích dẫn của tin trả lời tin cũ được điền sau khi trang đã hiện, không bắt trang phải chờ.
- Cuộn lên thì tải trước tin cũ khi còn cách đầu một màn hình, con lăn không còn khựng lại ở mỗi trang.
- Bấm `↑` khi ô soạn tin trống là chọn tin cuối (như `Ctrl+B`).
- Link nằm sau chữ không còn in địa chỉ ra sau chữ; địa chỉ hiện trên thanh tiêu đề khi rê chuột lên link.
- Nhãn đính kèm bằng tiếng Việt (`[ảnh]`, `[tệp]`, `[vị trí]`…), ❤ hiện đúng dạng emoji, gợi ý phím dưới ô soạn tin không còn bị cắt giữa chữ.
- Đổi thư mục chat bằng `Ctrl+Shift+↓` / `Ctrl+Shift+↑` (giống Telegram Desktop); `Ctrl+L` giờ là vẽ lại màn hình.
- Sửa lỗi: ảnh không tải được thì dòng *Đang tải ảnh…* nằm mãi trên thanh tiêu đề. Giờ lượt tải nào 60 giây không nhận được dữ liệu sẽ dừng và báo lý do.
- *Lưu ảnh* trong menu tin nhắn, và phím `S` khi đang xem ảnh, lưu ảnh vào thư mục tải xuống. `BONAGRAM_DOWNLOADS` đặt một thư mục cho mọi thứ ứng dụng lưu (chưa có thì tự tạo).
- Xem ảnh phóng to được: `+` / `-` tới ×8, phím mũi tên để dời, `0` về vừa khung.
- `Esc` khi không còn gì để huỷ sẽ đóng chat đang mở, như Telegram: tin nhắn khuất khỏi màn hình, bản nháp được giữ.
- Kéo chuột chỉ bôi chữ của tin nhắn (không lấy tên, giờ, dấu đã đọc, vạch ngày, trích dẫn, thẻ tệp hay tiêu đề khối code), và code được chép đúng như đã viết.
- Bấm vào tin nhắn và vào nút *Tệp* / *Gửi* có tác dụng lúc nhả chuột, nên bắt đầu kéo để bôi chữ không còn chọn tin hay mở ảnh.
- Tin gửi không được sẽ quay lại ô soạn tin (kèm tin đang trả lời và @nhắc tên); nếu bạn đang viết dở tin khác thì nó ở lại trong danh sách với dấu *chưa gửi được*.
- Thông báo: một lỗi không còn che các thông báo sau nó, thông báo dài xuống dòng thứ hai, lỗi bắt chờ và hết thời gian chờ của Telegram được nói bằng tiếng Việt.
- Mở chat, tìm kiếm và tải tin cũ sẽ thôi chờ sau 30 giây không có trả lời thay vì chờ mãi; chat trống nói rõ đang tải, tải lỗi hay thật sự chưa có tin.
- Sửa lỗi: ảnh của tin cũ không mở được khi tham chiếu tệp đã hết hạn.
- Bot: bấm được các nút dưới tin của bot (câu trả lời của bot hiện thành thông báo hoặc hộp cảnh báo, nút link mở địa chỉ, nút chép thì chép), bàn phím bot đưa ra nằm cố định trên ô soạn tin (bấm vào tiêu đề để thu gọn) và gửi chữ của nút, và gõ `/` sẽ gợi ý lệnh của bot. Nút cần ứng dụng Telegram (mini app, game, thanh toán) chỉ báo là chưa làm được.
- Gợi ý (`@` thành viên, `/` lệnh bot, `:` emoji) là danh sách ngay trên ô soạn tin, mỗi mục một dòng, tô màu phần chữ khớp; click được, và tin nhắn không còn bị đẩy lên khi danh sách mở. Emoji giờ chọn bằng `↑` `↓` thay cho `←` `→`.
- Tên đã tag trong ô soạn tin có màu cam, để biết người đó sẽ được báo.
- Tin nhắc tên hoặc trả lời bạn được báo cả khi chat đang tắt thông báo, và danh sách chat đánh dấu `@`.
- Chat lưu trữ hiện lại trong danh sách khi có tin mới (trước đây tin đó bị bỏ qua, không báo gì), và `Ctrl+K` tìm được chat lưu trữ theo tên.
- Máy ngủ lâu không còn làm chat bị khuyết một đoạn: khi Telegram không gửi lại được hết tin đã lỡ, các chat liên quan được tải lại.
- Mất kết nối được báo ở dòng dưới cùng, và tin còn đang gửi mang dấu `◷` thay cho `✓`.
- Tin thoại phát ngay trong app (mpv, `afplay` hoặc `ffplay`); `Ctrl+X` để dừng.
- Bình chọn hiện các lựa chọn và kết quả, bỏ phiếu được bằng cách click hoặc từ menu của tin.
- Chữ gõ dở được giữ lại khi thoát app.
- Tắt thông báo, chat ghim và chat lưu trữ cập nhật theo thay đổi bạn làm trên máy khác.
- `Ctrl+K` tìm được cả tin nhắn trong mọi chat: kết quả nằm dưới các chat và người khớp, chọn một tin là mở chat đúng chỗ tin đó mà không biến tin chưa đọc ở đó thành đã đọc.
- Thao tác trên nhiều tin cùng lúc: `Space` (hoặc *Chọn* trong menu tin nhắn) để đánh dấu, rồi `F` chuyển tiếp, `C` chép, `D` xoá tất cả.
- Bấm `Ctrl+U` hai lần liền là xoá hết ô soạn tin, kể cả tin nhiều dòng (`Ctrl+Z` để lấy lại).
- Khi app bị treo từ 2 giây trở lên, nó ghi chỗ đang kẹt và tải của máy vào `~/.config/bonagram/stall.log`, để không mất dấu nguyên nhân khi phải thoát app.
- macOS: file phiên đăng nhập được mã hoá bằng khoá cất trong Keychain (`session.enc` thay cho `session.json` ở lần mở đầu tiên; không phải đăng nhập lại). Bản chép hay bản sao lưu của thư mục cấu hình không còn mở được tài khoản. Bản cũ không đọc được file này: quay về bản cũ thì phải đăng nhập lại.
- Bảo mật: sticker hoặc ảnh chỉ vài byte nhưng khai kích thước khổng lồ không còn làm đầy bộ nhớ; app không giải mã chúng.
- Bảo mật: tệp nhận về mang dấu mà trình duyệt gắn cho tệp tải về, nên macOS và Windows kiểm tra chương trình trước lần chạy đầu. Tệp do bản cũ lưu thì không có dấu này.
- Bảo mật: nội dung chép không còn chứa ký tự điều khiển và ký tự ẩn mà màn hình không hiện.
- Bảo mật: nâng `brotli` và `klauspost/compress` để vá lỗ hổng đã công bố (nằm ở phần code app không dùng).

## v0.6.0

- Tìm trong chat (`Ctrl+F`) có ô tìm riêng ở đầu khung chat, ô soạn tin giữ nguyên chữ đang gõ; từ khớp được tô màu trong kết quả (không phân biệt hoa thường, có dấu hay không).
- Ai thả react vào tin của bạn thì có chuông và thông báo như tin mới ("Lan thả ❤ vào: …"), mỗi react một lần; chat tắt tiếng thì im lặng.
- Thông báo tin nhóm ghi rõ ai gửi ("Nhóm · Lan: …"; thông báo desktop có tiêu đề là tên nhóm, nội dung "Lan: …"), giống app Telegram.
- Sửa: tìm kiếm làm app thoát khi từ khớp nằm sau đoạn chữ tiếng Việt có dấu.
- Sửa: react vào tin của bạn vẫn báo chưa đọc sau khi mở lại app nếu chat có nhiều react (chỉ đợt đầu được đánh dấu đã đọc).

## v0.5.0

- Chuyển tiếp mở popup có ô tìm và danh sách chat: click hoặc Enter chỉ đánh dấu chat đích, Enter lần nữa (hoặc dòng *Gửi tới …*) mới gửi. Trước đây một click ở danh sách chat là gửi ngay, dễ gửi nhầm người.
- `Ctrl+V` đính kèm ảnh trong clipboard (ảnh chụp màn hình); kéo thả tệp vào terminal (cả ảnh thu nhỏ sau khi chụp màn hình) là đính kèm luôn thay vì hiện đường dẫn. Chữ đã gõ trước đó được giữ làm chú thích.
- Chú thích của tệp giữ định dạng (`**đậm**`, `` `code` ``, link) như tin nhắn thường.

## v0.4.0

**Tệp và video**
- Gửi và tải tệp hiện tiến trình (phần trăm và dung lượng) ở dòng tiêu đề; `Ctrl+X` huỷ lượt gửi/tải mới nhất. Tệp vượt giới hạn của Telegram (2 GB, 4 GB với Premium) bị chặn trước khi tải lên, và gửi lỗi giờ có báo lý do.
- Tệp mp4/mov/m4v được gửi dạng video xem được ngay trong Telegram (thời lượng, kích thước và phát trực tiếp đọc từ tệp; có ảnh bìa nếu máy cài `ffmpeg`).
- Ảnh gửi "dạng tệp" (không nén) có ảnh xem trước dưới thẻ tệp.

**Chat**
- Thư mục chat thành các tab trên danh sách (`Ctrl+L` hoặc bấm để đổi, số chưa đọc từng tab); hàng tab cuộn ngang bằng ‹ › hoặc con lăn khi không vừa.
- Chuột phải vào chat › Thư mục để thêm vào hoặc bỏ khỏi thư mục (lưu lên Telegram, thiết bị khác cũng đổi theo).
- "Đang soạn tin…" (và đang ghi âm, đang gửi ảnh, …) trong danh sách và tiêu đề chat; người khác cũng thấy khi bạn gõ. Trạng thái online ("đang hoạt động", "hoạt động 5 phút trước") dưới tên người.
- ✓/✓✓ cho tin cuối của bạn trong danh sách chat.

**Đọc tin**
- Chuột phải vào tin › Ai đã thả react: ai thả gì, lọc theo emoji; bấm vào người để mở chat với họ. Chỉ đọc; trong nhóm chỉ khi Telegram cho xem, kênh thì không.
- ←/→/Backspace/Delete trong ô soạn đi qua trọn một ký tự (dấu gõ tách rời, emoji ghép).

**Tài liệu**
- Hướng dẫn cài trên Linux (bản dựng sẵn đã thử trên Ubuntu, Fedora và Alpine); thêm năm ảnh minh hoạ (menu, reaction, thư mục, gửi tệp, cột thu gọn).

## v0.3.0

**Giao diện mới** (theo bản thiết kế)
- Tông graphite với một màu nhấn hổ phách; "Bonagram" và số chat chưa đọc phía trên ô tìm không viền; tiêu đề chat một dòng.
- Tin của bạn nằm trong khối nền ấm, giờ và ✓✓ ở dưới; mỗi ngày bắt đầu bằng dòng "─── Hôm nay ───"; trích dẫn có vạch theo màu tên người; reaction dạng ô; thẻ tệp và thẻ vị trí còn một dòng.
- Ô soạn khung bo tròn có nút kẹp giấy và nút gửi; dòng dưới cùng là các ô phím của chế độ đang dùng, ghi theo kiểu macOS hoặc Windows/Linux, thay cho thanh phím tắt tiếng Anh.
- Cửa sổ quá hẹp cho danh sách (dưới 76 cột với độ rộng mặc định), hoặc kéo thanh dọc hẳn sang trái, thì danh sách chat thu thành cột ô chữ viết tắt có màu, số chưa đọc, rê chuột để xem tên.

**Nhắn tin**
- Dấu đã đọc: `✓` khi đã gửi, `✓✓` khi đã được đọc, cập nhật trực tiếp.
- Ô soạn nhiều dòng: `Alt+Enter`/`Ctrl+J` xuống dòng, dán văn bản giữ nguyên các dòng, ô cao dần tới 6 dòng, `↑` `↓` lên xuống dòng, click để đặt con trỏ, `Ctrl+Z` hoàn tác. Con trỏ thật đi theo để bộ gõ tiếng Việt hiện đúng chỗ.
- Gợi ý emoji: gõ `:` + tên (`:haha`, `:camon`), chèn bằng `Tab`/`Enter`.
- Chuột phải vào tin: hàng reaction ở trên cùng (một click, hoặc phím 1–7), bên dưới là trả lời, chép, ghim, chuyển tiếp, sửa, xoá, link và tệp, mỗi mục có biểu tượng Nerd Font và phím tắt (`BONAGRAM_ICONS=off` để bỏ biểu tượng).
- Ghim và bỏ ghim tin (nhóm: báo cho mọi người hoặc im lặng; chat riêng: cho cả hai hoặc chỉ cho tôi).

**Chat**
- `Ctrl+K` tìm cả trên Telegram (người, nhóm, kênh theo tên hoặc `@username`) khi gõ từ 3 chữ, để nhắn cho người chưa có trong danh sách.
- Chuột phải vào chat: ghim hoặc bỏ ghim, tắt hoặc bật thông báo, xoá chat (chỉ phía tôi hoặc cho cả hai) hoặc rời nhóm.
- Đọc trên máy khác thì số chưa đọc trong app giảm theo ngay.

**Đọc tin**
- Click vào trích dẫn để nhảy tới tin gốc; click dòng Ghim để nhảy tới tin ghim, click tiếp để sang tin ghim cũ hơn (`Ghim 1/3`). Tin chưa tải thì mở cùng các tin quanh nó.

**Hiệu năng**
- Nhanh hơn v0.2.1 dù giao diện nhiều chi tiết hơn: vẽ lại chat 500 tin 1,15 ms (v0.2.1: 2,3 ms), một khung hình 0,10 ms (0,21 ms), gõ một phím trong bản nháp 5.500 ký tự 0,29 ms.

**Tài liệu**
- Viết lại README cả hai thứ tiếng: điểm nổi bật, bắt đầu nhanh, mục lục, hướng dẫn chia theo việc, bảng phím chia nhóm, và sửa các chỗ sai.

## v0.2.1

- Vẽ lại nhanh hơn: nội dung từng tin và dòng trích dẫn được vẽ một lần rồi dùng lại cho tới khi thay đổi. Vẽ lại một chat 500 tin mất gần bằng v0.1.0 (2,3 ms so với 2,1 ms trong benchmark), dù giờ mọi tin trả lời đều có trích dẫn và chữ có định dạng.
- `bench_test.go`: benchmark vẽ chat 500 tin (`go test -run TestPerfHeap -v -bench . -benchmem`).
- Đo lại trên tài khoản thật (README, mục "Bộ nhớ, CPU và dung lượng"): CPU lúc để yên và khi cuộn như v0.1.0; khi bật ảnh xem trước, RSS khoảng 60 MB sau khi mở chat có ảnh (bộ nhớ vật lý 18 đến 20 MB). Không còn tiến trình thừa sau Ctrl+Q trong 30 lần thử.
- Thêm nhật ký thay đổi này.

## v0.2.0 (so với v0.1.0)

**Đọc tin**
- Mọi tin trả lời đều hiện đang trả lời ai, nội dung gì (`↪ Tên: "nội dung"`); tin được trả lời cũ hơn các tin đã tải thì được tra một lần cho cả trang.
- Trong nhóm, tin mới đến mà thiếu thông tin người gửi không còn hiện tên nhóm: app lấy tên đã thấy ở tin trước, hoặc tải lại chat.
- Tin nhận về hiện định dạng: đậm, nghiêng, gạch chân, gạch ngang, chữ ẩn (mờ), code, mention, hashtag.
- Link màu xanh, click để mở, gạch chân khi rê chuột, là hyperlink OSC 8 (Cmd/Ctrl+click trên terminal hỗ trợ). Link ẩn sau chữ hiện kèm địa chỉ.
- Tệp hiện thành thẻ có nhãn màu theo loại, tên và dung lượng; video, âm thanh có thời lượng. Nhãn ở các chỗ khác nói rõ là gì (`[file] a.pdf · 2.3 MB`, `[voice] 0:12`, `[location]`, `[contact]`, `[poll]`); bản xem trước link không còn thêm `[media]`.
- Sticker tĩnh được vẽ ngay trong khung tin.
- Vị trí hiện thành thẻ có link Google Maps.
- Tin bị người khác xoá vẫn nằm trên màn hình tới khi mở lại app (cố ý).

**Viết tin**
- Gõ `@` trong nhóm để gợi ý thành viên (chỉ hỏi server khi gõ `@`); người không có username được mention bằng entity.
- Định dạng bằng ký hiệu: `**đậm**`, `__nghiêng__`, `~~gạch~~`, `||ẩn||`, `` `code` ``, khối ```` ``` ````, `[chữ](https://url)`. Sửa tin thì định dạng được đổi lại thành ký hiệu.
- `/position vĩ-độ, kinh-độ` (hoặc `/vitri`, hoặc dán link Google Maps) để gửi vị trí.

**Tìm và chép**
- `Ctrl+F` tìm trong nội dung tin của chat hoặc topic đang mở; `Enter` trên kết quả mở các tin quanh đó.
- Kéo chuột qua tin để bôi đen, thả chuột là chép.
- `L` trên một tin để chép các link của nó.

**Tệp, ảnh, video**
- `Enter` trên tệp lưu vào `~/Downloads` (không ghi đè), mở các loại an toàn, loại khác chỉ chỉ ra trong trình quản lý tệp. Lỗi nằm lại trên màn hình; liên kết tệp hết hạn thì app tự làm mới rồi tải lại. Click vào tệp chỉ chọn tin.
- Khung xem ảnh toàn màn hình chạy thêm giao thức iTerm2 (iTerm2, WezTerm, mintty, Rio, VS Code) và Sixel (foot, Windows Terminal 1.22+, Konsole, mlterm, contour). `BONAGRAM_IMAGES` nhận `kitty`, `iterm`, `sixel`, `blocks`.
- Video và GIF phát ngay trong terminal bằng mpv nếu có (đồ hoạ Kitty, Sixel hoặc ô chữ màu), không thì mở bằng trình phát hệ thống.

**Sửa lỗi**
- Reaction vừa thả hiện ngay; click vào tin là chọn được để thao tác, không cần Ctrl+B; đang chọn tin mà click ô nhập thì quay lại gõ.
- Windows: mở tệp và link bằng `rundll32` (trước đó gọi nhầm `xdg-open`).

**Giới hạn**: xem mục "Giới hạn" trong README. Chưa thử trên tài khoản thật: khung xem ảnh iTerm2/Sixel, phát video bằng mpv, gửi vị trí, gửi định dạng, Ctrl+F, tải tệp.
