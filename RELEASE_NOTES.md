# NXT Retro File 1.5

Ngày phát hành: 2026-12-01

## Thay đổi trong bản cập nhật

- Thêm xử lý tệp trùng tên như trên máy tính: Ghi đè / Giữ cả hai / Bỏ qua, kèm Áp dụng cho tất cả trong cùng lượt chép hoặc gửi.
- Copy và move tự gộp thư mục cùng tên; chỉ thay các tệp được chọn, giữ nguyên những tệp khác và dữ liệu không có trong bản vá.
- Áp dụng cùng cơ chế cho truyền tệp và thư mục qua Wi-Fi hoặc USB Windows. Khi có tệp trùng, trang gửi chờ lựa chọn trên máy rồi tiếp tục.
- Ghi đè qua tệp chờ và đổi tên sau khi chép đủ, không xóa hoặc cắt ngắn tệp cũ khi đang truyền. Hủy một tệp chưa hoàn tất sẽ giữ nguyên tệp cũ ở đích.
- Giữ quyền thực thi của tệp cũ khi thay bản vá để launch.sh và chương trình vẫn mở được. Tệp .sh / ELF mới nhận cũng có quyền chạy phù hợp.
- Áp dụng cho tất cả chỉ có hiệu lực trong lượt tác vụ, thư mục gửi hoặc nhóm tệp hiện tại; không trở thành thiết lập ghi đè mặc định cho lần sau.
- Cho phép gộp các thư mục Apps / Tools chứa bản vá cho app khác, đồng thời tiếp tục bảo vệ NXT Retro File đang chạy và các thư mục hệ thống.
- Giữ các tối ưu truyền file, MB/s và ETA, tạm dừng / tiếp tục / hủy, OTA đầy đủ ghi chú thay đổi, thông tin tác giả và QR donate.
- Phát hành đủ Brick Pro: Stock, NX Redux, NextUI, muOS, KNULLI; thêm Smart Pro S Stock với giao diện 1280×720 và OTA riêng đúng mẫu máy.

## Lưu ý

- Khi chép bản vá, chọn đúng thư mục đích, Ghi đè và bật Áp dụng cho tất cả nếu muốn thay toàn bộ tệp trùng trong lượt đó. Đóng app cần vá và chờ chép hoàn tất rồi mở lại.
- Những tệp không có trong bản vá được giữ nguyên. Nếu bản vá kèm checksums.sha256 hoặc cấu hình cần thay, hãy chép đủ các tệp đó.
- Khi di chuyển mà chọn Bỏ qua, tệp bị bỏ qua vẫn ở nguồn. Các tệp đã chép xong được giữ lại khi hủy lượt, giống thao tác chép trên máy tính.
- Không dùng Ghi đè để thay một thư mục bằng tệp hay ngược lại; hãy chọn Giữ cả hai / Bỏ qua. Gửi thư mục qua mạng gặp đích khác loại sẽ báo rõ để đổi tên hoặc chọn nơi nhận khác.
- USB Windows vẫn dùng ADB của ROM và Android Platform Tools trên PC. Đã kiểm tra phần mềm/giả lập và loopback; chưa có phép đo tốc độ hoặc thử tất cả ROM trên máy thật.
- Bản 1.1 / 1.2 có thể kiểm tra OTA lên 1.5 từ GitHub. Giữ nguyên thư mục data khi cài thủ công.
