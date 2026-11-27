# Truyền USB với PC Windows

Trên Brick mở **NXT Retro File → Truyền file → X Truyền USB Windows**. Màn hình kiểm tra ADB của ROM và hiển thị hướng dẫn. Cắm cáp USB có truyền dữ liệu vào cổng USB nối PC của Brick, rồi **A Bật truyền USB**.

Trên PC:

1. Tải **Android SDK Platform Tools cho Windows** từ https://developer.android.com/tools/releases/platform-tools và giải nén. Đây là bộ ADB chính thức của Google.
2. Đặt `Start_USB_Windows.bat` bên cạnh thư mục `platform-tools` (trong đó có `adb.exe`). Nếu ADB đã có trong PATH thì dùng được ngay.
3. Chỉ cắm một thiết bị ADB. Chạy `Start_USB_Windows.bat`; trang `http://127.0.0.1:18080` sẽ mở. Nhập PIN trên Brick rồi chọn file/thư mục như khi dùng Wi-Fi. Không cần cùng mạng Wi-Fi.
4. Khi xong, nhấn phím trong cửa sổ script để gỡ cổng chuyển tiếp của script. Trên Brick bấm X rồi A để tắt USB, hoặc Y để dùng Wi-Fi.

Đây là truyền file qua cáp bằng **ADB port forwarding**, không biến thẻ nhớ thành ổ USB trong File Explorer. App vẫn quản lý việc chấp nhận, tạm dừng, tiếp tục và hủy. Thẻ không bị xuất như thiết bị khối trong lúc app đang dùng.

Cần ROM đang cung cấp ADB và PC nhận đúng thiết bị; Windows có thể cần driver phù hợp. Nếu màn hình báo chưa thấy ADB, bật tính năng ADB/USB debug trong ROM nếu có. Không có ADB thì chế độ này chưa dùng được trên ROM đó. App không tự cài driver, thay kernel, khởi động daemon hay sửa cấu hình USB của ROM.

NX Redux/Stock/NextUI cần được kiểm tra trên đúng bản firmware của máy. muOS/KNULLI cũng cần ADB do ROM cung cấp; không suy ra hỗ trợ chỉ từ việc app chạy được. Chỉ cắm cáp sạc không bảo đảm có đường dữ liệu.

USB dùng cùng giao diện nhận file nhưng chỉ nhận kết nối loopback phía Brick qua cổng chuyển tiếp; không mở thêm chia sẻ Wi-Fi khi ở chế độ USB. Native API vẫn cần token riêng và không được đưa qua cổng này. Script chỉ tạo/gỡ ánh xạ TCP 18080 → 8080 của ADB, không chạy lệnh shell trên Brick.
