# NXT Retro File 1.2

Ngày phát hành: 2026-11-28

## Thay đổi trong bản cập nhật

- Tối ưu nhận file lớn qua Wi-Fi: giảm ghi metadata và đồng bộ thẻ lặp sau mỗi khối; vẫn lấy vị trí truyền tiếp từ tệp tải dở khi mở lại.
- Gom các lần đọc TCP nhỏ trước khi ghi thẻ, tái dùng bộ đệm nhỏ và tự điều chỉnh cỡ khối gửi từ 1 tới 32 MiB theo kết nối; không giữ cả khối lớn trong RAM của Brick.
- Tạm nhường việc quét/đếm thẻ cho các tác vụ đang truyền hoặc sao chép. Giảm dữ liệu trạng thái và bỏ giữ khóa truyền trong khi gửi phản hồi cho giao diện.
- Tạm dừng, tiếp tục và hủy chạy qua luồng I/O nền để giao diện tiếp tục nhận phím khi bộ xử lý chậm; giảm nhịp vẽ lặp và sửa việc toast có thể lưu lại quá lâu.
- Hiển thị MB/s từ byte thực nhận trên Brick và thời gian còn lại trong Trung tâm tác vụ, giúp theo dõi tốc độ file lớn.
- Thêm mục Truyền USB với Windows: ở màn hình Truyền file bấm X. Dùng ADB của ROM và script Start_USB_Windows.bat; cần Android Platform Tools trên PC và cáp dữ liệu.
- Chế độ USB dùng giao diện web qua ADB port forwarding, yêu cầu PIN và xác nhận trên Brick, chỉ chấp nhận kết nối loopback phía Brick; không xuất thẻ đang dùng thành ổ USB.
- Tăng tốc tra cứu tệp con trong thư mục lớn và giảm ghi lại hồ sơ thư mục không thay đổi. Giữ menu Tạm dừng / Tiếp tục / Hủy, OTA, thông tin tác giả và ảnh QR nguyên bản.
- Sửa thời điểm lưu thông tin Release OTA trước khi cho tải để gói đã chuẩn bị có thể khôi phục đầy đủ ghi chú sau khi mở lại.

## Lưu ý

- USB là ADB port forwarding, không phải ổ đĩa USB trong File Explorer. ROM phải có ADB hoạt động và Windows phải nhận đúng thiết bị; xem HUONG_DAN_USB.md trong gói USB Windows.
- Các gói vẫn dành cho NX Redux, NextUI, Stock, muOS và KNULLI với đúng thư mục từng ROM. Khả năng USB còn phụ thuộc ADB của ROM; app sẽ báo khi chưa phát hiện được.
- Đã kiểm tra phần mềm/giả lập và luồng chuyển tiếp TCP mô phỏng USB. Chưa có đo Wi-Fi hoặc truyền USB trên Brick Pro thật; không quy đổi số đo loopback thành tốc độ Wi-Fi thực tế.
- Bản đang dùng 1.1 có thể cập nhật 1.2 trong mục OTA. Giữ máy bật khi cài.
