# NXT Retro File 1.7

Ngày phát hành: 2026-12-21

## Thay đổi trong bản cập nhật

- Mở khóa các thư mục hệ thống .system, .userdata, .tmp_update: khi bật Tệp ẩn có thể mở, chép, di chuyển, đổi tên, tạo thư mục và xóa như thư mục thường.
- Chỉ còn khóa thư mục của chính NXT Retro File: .nxtfile (thùng rác, bản sao lưu, tệp đang nhận) và thư mục app đang chạy.
- Trước khi xóa hoặc di chuyển thư mục hệ thống, máy hiện thêm dòng cảnh báo màu đỏ; trang Wi-Fi / USB hỏi xác nhận kèm cảnh báo.
- Giữ các chức năng của 1.6: bật / tắt Tệp ẩn, đếm số mục đang ẩn, ô Hiện tệp ẩn trên trang Wi-Fi / USB và OTA.

## Lưu ý

- Bật tại Cài đặt → Tệp ẩn, hoặc trong Tệp tin bấm Y, ↑ rồi A.
- .system, .userdata, .tmp_update là nơi ROM lưu tệp khởi động, cài đặt và dữ liệu. Nên chép một bản dự phòng ra máy tính trước khi sửa hoặc xóa.
- Khi chưa chắc, chọn Đưa vào thùng rác và khôi phục ngay trong app nếu cần, trước khi tắt máy.
- Máy có mã PIN truy cập trang Wi-Fi / USB cũng mở được các thư mục này. Tắt chia sẻ khi không dùng.
- Từ bản 1.1, 1.2, 1.5 hoặc 1.6: vào Cài đặt → Cập nhật OTA, bấm A để kiểm tra, Y để tải, rồi A để cài. Dữ liệu trong thư mục data được giữ nguyên.
- Có đủ gói Brick Pro (Stock, NX Redux, NextUI, muOS, KNULLI) và Smart Pro S (Stock, NX Redux). Đã kiểm tra bằng phần mềm / giả lập ARM64; chưa thử trên tất cả ROM của máy thật.
