# NXT Retro File 1.8

Ngày phát hành: 2026-12-22

## Thay đổi trong bản cập nhật

- Trang truyền Wi-Fi / USB (máy tính, Android, iPhone) tự hiện tệp và thư mục ẩn khi trên máy đã bật Cài đặt → Tệp ẩn. Trước đây phải tick riêng ô Hiện tệp ẩn trên trang.
- Hộp Chọn thư mục khác trên thẻ có thêm ô Hiện tệp ẩn, để chọn thư mục ẩn làm nơi nhận tệp.
- Ô Hiện tệp ẩn trên trang vẫn bật / tắt được riêng cho lần mở trang đó, không làm đổi cài đặt trên máy.
- Sửa lỗi hiếm khi khởi động: worker ghi tệp báo sẵn sàng trong một bước.
- Giữ các chức năng của 1.7: thư mục hệ thống sửa được, chỉ khóa thư mục của NXT Retro File (.nxtfile, thùng rác) và cảnh báo trước khi xóa.

## Lưu ý

- Bật Tệp ẩn trên máy rồi mới mở trang. Nếu trang đang mở, bấm Làm mới.
- .system, .userdata, .tmp_update là nơi ROM lưu tệp khởi động, cài đặt và dữ liệu. Nên chép một bản dự phòng ra máy tính trước khi sửa hoặc xóa.
- Máy có mã PIN truy cập trang Wi-Fi / USB cũng thấy được các thư mục ẩn khi Tệp ẩn đang bật. Tắt chia sẻ khi không dùng.
- Từ bản 1.1, 1.2, 1.5, 1.6 hoặc 1.7: vào Cài đặt → Cập nhật OTA, bấm A để kiểm tra, Y để tải, rồi A để cài. Dữ liệu trong thư mục data được giữ nguyên.
- Có đủ gói Brick Pro (Stock, NX Redux, NextUI, muOS, KNULLI) và Smart Pro S (Stock, NX Redux). Đã kiểm tra bằng phần mềm / giả lập ARM64; chưa thử trên tất cả ROM của máy thật.
