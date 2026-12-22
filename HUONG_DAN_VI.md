# NXT Retro File 1.9 — Âm lượng theo máy

- **ROM Stock:** xem nhạc hoặc phim trong File dùng đúng mức âm lượng của máy. ↑↓ chỉnh âm lượng máy theo 20 nấc, giống phím âm lượng bên hông, và mức đó được giữ sau khi đóng File.
- **ROM khác:** ↑↓ vẫn chỉnh âm lượng riêng của phần xem trước như bản cũ.
- Đồng hồ lấy giờ của máy và đổi đúng lúc sang phút.

# Hiển thị và sửa tệp ẩn (từ 1.6)

- **Bật/tắt:** Cài đặt → **Tệp ẩn**, hoặc trong Tệp tin bấm **Y → ↑ → A**. Mặc định đang ẩn; lựa chọn được nhớ.
- Tệp ẩn là các mục có tên bắt đầu bằng dấu chấm, như `.DS_Store`, `._tên-tệp`, `.Trashes`. Khi hiện, tên có màu nhạt hơn và dùng được mọi thao tác: mở, chép, di chuyển, đổi tên, xóa.
- Khi đang ẩn, dòng cuối bảng ghi số mục ẩn trong thư mục.
- `.system`, `.userdata`, `.tmp_update` là thư mục hệ thống của ROM: mở, chép, sửa, xóa được, có cảnh báo trước khi xóa hoặc di chuyển. Nên chép dự phòng trước khi sửa.
- Chỉ `.nxtfile` và thư mục NXT Retro File ghi **Đã khóa**, vì app đang dùng chúng.
- Trang Wi-Fi/USB (máy tính, Android, iPhone) tự hiện tệp ẩn khi trên máy đang bật **Tệp ẩn**. Ô **Hiện tệp ẩn** trên trang và trong hộp chọn thư mục nhận đổi được riêng cho lần mở trang đó.

# Chép bản vá như trên máy tính (từ 1.5)

1. Đóng app cần vá, mở NXT Retro File.
2. Copy/move thư mục bản vá vào đúng thư mục cha đang chứa app, hoặc gửi thư mục qua Wi-Fi/USB.
3. Thư mục cùng tên sẽ được gộp. Với tệp trùng, chọn **Ghi đè / Giữ cả hai / Bỏ qua** bằng ↑↓ và A.
4. Bấm **X** để bật/tắt **Áp dụng cho tất cả trong lượt này**. B để hủy cả tác vụ đang hỏi.
5. Chỉ các tệp có trong bản vá được xử lý; các tệp khác được giữ nguyên. Chép đủ checksums.sha256 nếu gói vá có tệp đó.
6. Chờ chép hoàn tất rồi mở lại app đích. Không chép đè chính NXT Retro File đang chạy; dùng OTA để cập nhật File.

Di chuyển và Bỏ qua: tệp bị bỏ qua vẫn còn ở nguồn. Hủy lượt giữ lại những tệp đã hoàn tất.
Qua Wi-Fi/USB, trang gửi sẽ chờ lựa chọn trên máy rồi tiếp tục; không cần gửi lại các byte đã nhận đủ.
Nếu đích là thư mục trong khi nguồn là tệp (hoặc ngược lại), Ghi đè bị chặn để tránh xóa cả thư mục.
Giải nén ZIP/RAR vẫn tạo thư mục mang tên lưu trữ. Với ZIP bản vá nhỏ, giải nén trước rồi dùng Copy để gộp/ghi đè.

# NXT Retro File 1.2 — TrimUI Brick Pro

Nâng từ bản 0.3.1 Fix1 đã sửa khởi động; giữ tính năng quản lý tệp, xem trước, PDF/EPUB, ZIP/RAR, Wi-Fi và menu Tạm dừng/Tiếp tục/Hủy. Bản 1.2 tối ưu luồng nhận file lớn, giảm tải cho thẻ/giao diện và thêm truyền USB với Windows qua ADB của ROM. Mỗi gói có cấu hình và tệp mở riêng cho ROM.

## Chép đúng gói và đúng đường dẫn

Thoát ứng dụng trước. Giải nén toàn bộ gói dành cho ROM đang dùng vào gốc thẻ; riêng KNULLI là gốc phân vùng SHARE (/userdata trên máy). Không tạo thêm một thư mục mang tên ZIP bên ngoài. Giữ nguyên thư mục data đã có trong app.

| ROM | Tệp khởi chạy, tính từ gốc thẻ hoặc SHARE |
| --- | --- |
| NX Redux | Tools/NXT Retro File.pak/launch.sh |
| NextUI | Tools/tg5040/NXT Retro File.pak/launch.sh |
| Stock | Apps/NXT_Retro_File/launch.sh — có config.json đi kèm |
| muOS | MUOS/application/NXT_Retro_File/mux_launch.sh |
| KNULLI | roms/ports/NXT Retro File.sh — giữ thư mục roms/ports/NXT_Retro_File bên cạnh |

NextUI/NX Redux mở từ Tools; Stock mở từ Apps; muOS mở từ Applications; KNULLI cập nhật danh sách game rồi mở từ Ports. muOS runner dùng hàm hệ thống SETUP_APP và lấy thẻ nội dung từ GET_VAR, có hỗ trợ vị trí runtime của ROM. KNULLI không chép vào phân vùng BOOT.

Cài ZIP ứng dụng trong File chỉ nhận cấu trúc thư mục đúng ROM hiện tại, kiểm tra ROM và sao lưu trước khi cài. Gói KNULLI có shortcut .sh nằm ngoài thư mục payload cần chép đầy đủ bằng công cụ của ROM; bộ cài trong File không tự cài tệp ngoài thư mục giao dịch. Đây là giới hạn của bộ cài ZIP, không ảnh hưởng xem/giải nén dữ liệu.

Bản 1.2 có kiểm tra phần mềm/giả lập và mô hình khởi động theo từng ROM; chưa xác nhận trực tiếp trên cả năm ROM của máy thật. Khi lỗi, lấy data/launch.log, worker.log, startup-report.txt và integrity.log trong thư mục app của đúng ROM.

## Wi-Fi và tốc độ file lớn trong 1.2

Bật chia sẻ trong mục Truyền file rồi gửi như cũ. Trang gửi tự điều chỉnh cỡ khối; trên Brick xem MB/s ngay ở Truyền file/thanh tác vụ, hoặc **START** để xem tiến độ và thời gian còn lại. Tốc độ này lấy từ dữ liệu Brick thực nhận. Mất kết nối vẫn có thể tiếp tục; Tạm dừng và Hủy giữ hai chức năng riêng biệt.

App giảm ghi hồ sơ truyền lặp, gom ghi bằng bộ đệm nhỏ và tạm nhường việc quét thẻ cho truyền/chép. Không có số MB/s máy thật được bảo đảm: Wi-Fi, vị trí máy, nguồn gửi và thẻ vẫn ảnh hưởng kết quả.

## Truyền USB với Windows

Ở **Truyền file → X**, xem trạng thái ADB của ROM, cắm cáp USB dữ liệu và **A Bật truyền USB**. Trên PC tải gói USB Windows trong Release, cài Android Platform Tools chính thức rồi chạy `Start_USB_Windows.bat`. Mở `http://127.0.0.1:18080`, nhập PIN trên Brick và gửi như qua Wi-Fi. Không cần cùng mạng.

Đây là chuyển tiếp mạng qua ADB, không hiện thẻ như ổ USB trong File Explorer. Cần ADB của ROM và driver/thiết bị được Windows nhận. App không tự thay cấu hình USB, xuất thiết bị khối hay cài driver; nếu ROM thiếu ADB, màn hình sẽ báo. Xem `companion/HUONG_DAN_USB.md` trong Source hoặc `HUONG_DAN_USB.md` trong ZIP USB Windows. **Y** tại hộp USB chuyển sang Wi-Fi; hoàn tất/tạm dừng lượt truyền trước khi đổi đường kết nối.

## OTA và nội dung thay đổi

Cài 1.1 thủ công một lần. Sau đó vào **MENU → Cập nhật OTA**: **A** kiểm tra, **↑/↓** cuộn toàn bộ nội dung thay đổi, **L1/R1** chuyển trang, **Y** tải, **X** hủy kiểm tra/tải, **B** quay lại. Khi tải và kiểm tra xong, **A** mở xác nhận cài; **A** lần nữa để cập nhật và mở lại app.

Nguồn là **SpringThong/NXT-Retro-File → Releases**, chỉ lấy bản ổn định có số phiên bản lớn hơn. Mỗi ROM được chọn đúng ZIP riêng, kiểm tra SHA-256, cấu trúc và kiến trúc. Hoàn tất hoặc hủy tác vụ chép/di chuyển/nhận Wi-Fi trước khi cài. Dữ liệu trong `data` được giữ nguyên; có sao lưu tệp app và phục hồi giao dịch bị gián đoạn. Giữ máy bật trong lúc cài.

Nếu repo chưa có Release, màn hình sẽ báo chưa có bản phát hành. Cách đưa bản mới lên GitHub, tên ZIP và workflow tự build xem **OTA_GITHUB.md** trong gói mã nguồn/tệp hướng dẫn đi kèm.

## Thông tin và donate

Vào **MENU → Thông tin & Donate**. Người làm **Nguyễn Xuân Thông**, email **nxthong1401@gmail.com**, Zalo **0339838267**. **L1/R1** chuyển sang donate: **MoMo 0339838267** và ảnh QR ngân hàng nguyên bản do tác giả cung cấp; **X** phóng/thu QR.

## Tạm dừng và hủy riêng biệt

Bấm **START → chọn tác vụ → A hoặc Y** để mở menu:

- **Tạm dừng tác vụ:** giữ dữ liệu đã chép để tiếp tục. Khi đã dừng, lựa chọn này đổi thành **Tiếp tục tác vụ**.
- **Hủy tác vụ:** dừng hẳn và bỏ tiến trình khỏi danh sách cùng thanh trạng thái. Dữ liệu Wi-Fi đang tải dở được xóa; tác vụ đã hủy không tự xuất hiện lại khi mở app.
- **Quay lại:** đóng menu.

Áp dụng cho chép, di chuyển và nhận tệp/nguyên thư mục qua Wi-Fi. Trong mục Truyền file, chọn yêu cầu đang nhận rồi A cũng mở menu này. Yêu cầu chưa nhận có lựa chọn **Nhận tệp / Hủy yêu cầu**.

Hủy không hoàn tác tệp đã xử lý xong: tệp nhận/chép xong được giữ, tệp đã di chuyển vẫn nằm ở đích. Phần chưa di chuyển giữ ở nguồn. Khi tiếp tục Wi-Fi, nếu trang web hiện nút **Tiếp tục tệp đang gửi**, bấm nút đó sau khi tiếp tục trên Brick. Khi hủy, trang web kết thúc lượt gửi và bỏ nút tiếp tục; chọn lại tệp nếu muốn gửi một lượt mới.

## Các chức năng

- Đúng tên **Trang chủ, Tệp tin, Truyền file, Tác vụ, Công cụ, Cài đặt**. Nhãn thanh bên xuống hai dòng để giữ cỡ chữ lớn.
- Đọc **PDF/EPUB ngay trong app**, lật trang, phóng/di chuyển PDF và đổi cỡ chữ EPUB. EPUB dùng font tiếng Việt đi kèm.
- Xem danh sách **ZIP/RAR thông thường**, xem thông tin tệp trong lưu trữ và giải nén toàn bộ tới thư mục bạn chọn. Cài ứng dụng là lựa chọn riêng trong menu ZIP.
- Chọn **Đưa vào thùng rác / Xóa vĩnh viễn**. Thùng rác có xóa một mục hoặc dọn hết, đều cần xác nhận trước khi xóa vĩnh viễn.
- Giảm công việc đo/vẽ chữ, tái dùng ảnh chữ và mặt nạ bo góc. Đọc danh sách và cập nhật trạng thái chạy nền, có loại bỏ kết quả thư mục cũ khi chuyển nhanh. Ghi tùy chọn được gom vào luồng nền.
- Giữ giao diện lớn 1024×768, gửi tệp/nguyên thư mục, chọn đích bất kỳ, nối tiếp truyền dở, giỏ gom, chép/di chuyển/đổi tên, sao lưu và khôi phục app.

## Phím điều khiển

| Phím | Chức năng |
| --- | --- |
| D-pad | Di chuyển con trỏ |
| A / B | Mở/xác nhận / quay lại |
| Trái từ ô đầu hàng Trang chủ hoặc bảng trái | Chọn thanh bên |
| D-pad lên/xuống + A ở thanh bên | Chọn chức năng, gồm Cài đặt |
| L1 / R1 | Chuyển sáu chức năng; trong PDF/EPUB là chuyển trang |
| MENU | Vào Cài đặt |
| X / Y trong Tệp | Chọn nhiều / menu thao tác |
| SELECT | Đổi bảng trái/phải |
| START | Trung tâm tác vụ |
| L2 / R2 | Sáng-tối / giỏ gom |
| A / X / Y khi chọn thư mục | Vào thư mục / dùng vị trí này / tạo thư mục mới |
| X / Y khi nhập tên | Xóa ký tự / chữ hoa |

Cài đặt có sáng/tối, một/hai bảng, cỡ chữ lớn/rất lớn, sắp xếp, dung lượng thẻ, hướng dẫn, OTA, Thông tin & Donate và thoát. Các lựa chọn được nhớ cho lần mở sau.

## Mở và đọc PDF / EPUB

Trong **Tệp tin**, chọn tài liệu và bấm **A**. Bộ đọc nằm ngay trong File.

| Thao tác | PDF | EPUB |
| --- | --- | --- |
| L1 / R1 | Trang trước / sau | Trang trước / sau |
| X | Đổi mức zoom | Đổi cỡ chữ |
| D-pad lên/xuống | Cuộn trang đang phóng | Di chuyển nếu trang lớn |
| D-pad trái/phải | Di chuyển khi phóng; chuyển trang khi vừa trang | Chuyển trang |
| Y | Đặt lại vừa chiều rộng | Đặt lại cỡ chữ mặc định |
| B | Đóng tài liệu, về danh sách tệp | Đóng sách, về danh sách tệp |

PDF mặc định vừa **chiều rộng**; cuộn xuống để đọc phần dưới. Bấm X chuyển giữa vừa trang, 150%, 200%, 300% và vừa chiều rộng. EPUB được dàn chữ theo màn hình; thay cỡ chữ có thể thay số trang. Trang mới được xử lý nền, giao diện vẫn nhận phím. Chỉ giữ trang đang hiển thị và kết quả chờ; không vẽ sẵn toàn bộ sách.

Giới hạn ảnh trang đầu ra là 5 megapixel, bộ nhớ cache MuPDF đặt mục tiêu 32 MiB. Tài liệu nặng vẫn có thể cần thời gian mở/dàn chữ. PDF/EPUB có mật khẩu, DRM và MOBI chưa được hỗ trợ. `.pub` là EPUB đổi đuôi vẫn mở được; tệp Microsoft Publisher thật cần chuyển sang PDF/EPUB trước.

## Xem và giải nén ZIP / RAR

- **A trên ZIP/RAR:** xem danh sách nội dung. D-pad chọn/cuộn, A xem thông tin mục đang chọn.
- **X trong danh sách lưu trữ:** chọn nơi giải nén.
- **Y trong danh sách lưu trữ:** menu **Giải nén đến thư mục… / Thông tin lưu trữ**; riêng ZIP có thêm **Cài ứng dụng từ ZIP**.
- Hoặc tại Tệp tin chọn lưu trữ → **Y → Giải nén ZIP / RAR**.
- Trong hộp chọn đích: trái/phải dùng lối tắt, **Y** duyệt bất kỳ thư mục người dùng nào, **X** chọn nơi hiện tại. A bắt đầu tác vụ giải nén.

Dùng được với lưu trữ ảnh, sách, nhạc, phim và dữ liệu thường; không cần chứa gói NXT. Giải nén tạo thư mục mang tên lưu trữ bên trong đích, giữ thư mục con; tên trùng được thêm số để giữ cả hai.

Ví dụ `Bo_sach.rar` giải nén tới `/Books` sẽ thành `/Books/Bo_sach/...`.

Hỗ trợ ZIP và RAR4/RAR5 dạng một tệp, gồm RAR solid đã kiểm tra. RAR chia nhiều tệp/volume, có mật khẩu hoặc dùng từ điển nén trên 64 MiB chưa được hỗ trợ. Giới hạn 20.000 mục mỗi lưu trữ. CRC, kích thước, đường dẫn và liên kết được kiểm tra trước khi hoàn tất. Lỗi giải nén không thay thư mục đích cũ.

V0.3 xem danh sách và thông tin trong ZIP/RAR; để mở một PDF/EPUB/ảnh nằm bên trong, giải nén trước rồi bấm A trên tệp đã giải nén.

## Xóa tệp và thùng rác

Trong Tệp tin chọn một hoặc nhiều mục → **Y → Xóa tệp / thư mục…**:

1. **Đưa vào thùng rác** là lựa chọn mặc định. Có thể khôi phục sau; dung lượng vẫn được giữ.
2. **Xóa vĩnh viễn** mở thêm màn hình xác nhận. Kiểm tra tên mục, rồi A xác nhận; B quay lại.

Vào **Trang chủ → Thùng rác**:

- **A:** khôi phục mục đang chọn; không thay tệp cùng tên đã có.
- **X:** xóa vĩnh viễn mục đang chọn, sau khi xác nhận.
- **Y:** dọn các mục hiện có trong thùng rác, sau khi xác nhận.

Xóa chạy thành tác vụ để giao diện tiếp tục nhận phím. Xóa vĩnh viễn là gỡ tệp khỏi hệ thống tệp, không phải xóa bảo mật từng ô nhớ. Dừng một tác vụ xóa có thể để lại một phần mục đã bị xóa. Các vị trí hệ thống và app đang chạy được bảo vệ.

## Gửi tệp / nguyên thư mục từ PC và điện thoại

1. Trên Brick vào **Truyền file**, chọn bật chia sẻ. Hai thiết bị dùng cùng mạng.
2. Mở địa chỉ đang hiện hoặc quét QR. Nhập PIN sáu số của Brick.
3. Chọn nhiều tệp, **Chọn thư mục**, hoặc kéo thả một thư mục trên PC.
4. Chọn Music/Movies/Books hoặc **Chọn thư mục khác trên thẻ…**. Có thể đi sâu và tạo nơi nhận mới.
5. Bấm gửi. Trên Brick mở yêu cầu, **Y** chọn lại đích nếu muốn, X chọn thư mục rồi A nhận. Gửi nguyên thư mục chỉ cần xác nhận một lần.
6. Tệp truyền tuần tự theo khối, giữ cấu trúc con. Thư mục trùng tên được gộp; tệp trùng sẽ hỏi Ghi đè / Giữ cả hai / Bỏ qua trên máy.

Ví dụ `Album/Disc 1/Bài hát.flac`, nhận tại `/Music/Nhạc Việt` sẽ thành `/Music/Nhạc Việt/Album/Disc 1/Bài hát.flac`.

Trình chọn thư mục trên điện thoại tùy hệ thống/trình duyệt. Nếu không chọn được, gửi ZIP/RAR rồi giải nén trong app. Nút chọn thư mục có thể không cung cấp thư mục rỗng; kéo thả sẽ giữ thư mục rỗng nếu trình duyệt cung cấp chúng.

Mất kết nối: giữ trang, bấm **Tiếp tục**. Nếu tải lại trang/khởi động app lại, chọn lại đúng tệp hoặc nguyên thư mục ban đầu để nối tiếp. Mỗi lượt thư mục tối đa 10.000 mục, danh sách tối đa 2 MB.

Truyền dùng bộ đệm nhỏ, khối tối đa 8 MiB. SHA-256 tùy chọn thêm một lượt đọc thẻ; đây là hash do Brick tính. Tốc độ hiển thị là số đo thực trong phiên, phụ thuộc Wi-Fi và thẻ. Chưa có số đo v0.3 trên Wi-Fi máy thật.

## Các loại xem trước khác

- Ảnh PNG/JPEG/BMP/GIF khung đầu: A mở, X đổi vừa màn hình/2×/4×, D-pad di chuyển, B đóng. Tối đa 12 megapixel / 32 MB mỗi ảnh.
- Văn bản TXT/MD/JSON/INI/CFG/CONF/LOG/XML/CSV/SH/YAML: cuộn, trái/phải lật đoạn. Chỉ xem, không thực thi; tối đa 256 KiB đầu, có ghi chú nếu giới hạn.
- Nhạc MP3/FLAC/WAV/AAC/M4A/Ogg/Opus và video MP4/MKV/AVI/WebM/TS theo codec hỗ trợ: A phát/dừng, trái/phải tua 10 giây, lên/xuống âm lượng (ROM Stock: âm lượng của máy), B đóng. Chưa có playlist/phát nền. Bộ phát nhanh dùng FFmpeg phần mềm; không cam kết 60 fps, video nặng và video không có âm thanh chưa hỗ trợ.
- ROM game và định dạng chưa có trình xem chỉ hiện thông tin. Chưa tự gọi app khác.

## Cài ZIP ứng dụng và khôi phục

Tính năng này là một lựa chọn riêng, không phải điều kiện để xem/giải nén ZIP/RAR.

1. Đóng app cần cập nhật, chọn ZIP → **Y → Cài ứng dụng từ ZIP**.
2. Kiểm tra tên, phiên bản cũ/mới, đường dẫn, dung lượng. Lên/xuống xem từng app nếu gói có nhiều app.
3. Gói không ghi rõ ROM cần X xác nhận dành cho ROM đang dùng. A bắt đầu cài và sao lưu.
4. Xem tại Tác vụ. Khôi phục ở **Công cụ → Khôi phục ứng dụng**.

Nhận gói `Tools/Tên.pak/launch.sh`, thư mục `.pak` hoặc gói phẳng có launch.sh + pak.json. Tối đa tám app / 20.000 mục mỗi ZIP. Gói sai ROM theo metadata, ELF sai kiến trúc, nguồn/ROM/bản vá hệ thống, liên kết và đường dẫn thoát đích bị từ chối. Không thực thi script trong ZIP.

Ứng dụng cũ được sao lưu nguyên thư mục. Giữ data/profiles/playlists/config/settings/addons phổ biến; tài nguyên thuộc checksum gói mới được ưu tiên. Khôi phục dùng dữ liệu của bản sao lưu được chọn; bản hiện tại được sao lưu thêm. Bản sao lưu chiếm dung lượng thật; v0.3 chưa có nút xóa bản sao lưu app.

Bộ cài ZIP thông thường không thay chính NXT Retro File khi đang chạy. Dùng mục OTA để app tự dừng rồi cập nhật, hoặc thoát và chép gói mới từ máy tính.

## Kiểm tra và nhật ký

- Xem `data/launch.log`, `worker.log`, `startup-report.txt`, `integrity.log` trong thư mục app khi có lỗi.
- `check-startup.sh` kiểm tra tệp, tài nguyên và khả năng nạp chương trình. Không cần core ngoài gói.
- Đã kiểm tra backend/race detector, frontend ARM64 giả lập, PDF chữ/trang ảnh, EPUB tiếng Việt/cỡ chữ, RAR4/RAR5/solid, giải nén ZIP dữ liệu thường, xóa và thùng rác, truyền 64 MiB có đối chiếu SHA-256/nối tiếp và trang web gửi nguyên thư mục.
- Bài đo render là cùng môi trường QEMU; thử độ phản hồi có cố tình trì hoãn bộ xử lý. Đây không phải FPS màn hình hay độ trễ nút vật lý trên Brick.
- Ảnh trong mã nguồn là render native với dữ liệu thử. **Các gói 1.2 chưa được thử trực tiếp trên tất cả ROM của máy thật**; vẫn cần xác nhận phím, SDL/âm thanh, Wi-Fi, hiệu năng và ngủ/thức trên Brick.
