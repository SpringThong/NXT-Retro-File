# OTA qua GitHub — NXT Retro File 1.1

Nguồn cập nhật được cấu hình sẵn: **SpringThong/NXT-Retro-File**.

Cài gói 1.1 đúng ROM thủ công một lần. Từ các bản sau, trên Brick vào **MENU → Cập nhật OTA**. Ứng dụng đọc bản phát hành ổn định đã Publish trong GitHub Releases, chọn đúng gói ROM và hiện đầy đủ phần nội dung thay đổi. Chỉ đẩy mã nguồn lên GitHub mà chưa tạo Release thì chưa có bản OTA mới.

## Cách đơn giản: đưa bản build lên Releases

1. Tạo repository **Public**, tên `NXT-Retro-File`, trong tài khoản **SpringThong** nếu chưa có. Địa chỉ dự kiến: https://github.com/SpringThong/NXT-Retro-File.
2. Vào **Releases → Draft a new release**. Bản đầu dùng tag `v1.1`, title `NXT Retro File 1.1`. Với bản sau, tăng phiên bản, ví dụ `v1.2`.
3. Dán toàn bộ `RELEASE_NOTES.md` của đúng bản build vào phần mô tả. Ghi rõ chức năng mới, lỗi đã sửa, cách dùng và lưu ý nếu có. Đây là nội dung được hiển thị ngay trong OTA trên máy; không được để trống.
4. Đính kèm **đủ 5 gói ROM**, `SHA256SUMS`, và gói Source nếu muốn công khai mã nguồn. Tải xong tất cả mới Publish; không đánh dấu prerelease.
5. Trên Brick có Wi-Fi và ngày giờ đúng, vào OTA rồi bấm **A Kiểm tra**. Máy đang dùng 1.1 sẽ báo đang ở bản mới nhất khi Release là 1.1. Chỉ bản có số lớn hơn mới hiện nút tải.

Tên các tệp cần giữ chính xác, ví dụ bản 1.2:

| ROM | Tệp Release |
| --- | --- |
| NX Redux | `NXT_Retro_File_v1.2_BrickPro_NXRedux.zip` |
| NextUI | `NXT_Retro_File_v1.2_BrickPro_NextUI.zip` |
| Stock | `NXT_Retro_File_v1.2_BrickPro_Stock.zip` |
| muOS | `NXT_Retro_File_v1.2_BrickPro_muOS.zip` |
| KNULLI | `NXT_Retro_File_v1.2_BrickPro_KNULLI.zip` |

Không chỉ đổi tên ZIP cũ: phiên bản trong chương trình, metadata và gói phải trùng với tag. Công cụ build bên dưới tự đồng bộ các chỗ này. Không sửa các tệp của Release đã công bố; tạo phiên bản mới cho bản sửa.

## Tự build và phát hành khi đẩy mã nguồn

Mã nguồn có sẵn `.github/workflows/release.yml`. Workflow này tải SDK có kiểm tra SHA-256, build ARM64, chạy các kiểm tra rồi tạo Release kèm toàn bộ ZIP và nội dung thay đổi. Bản đã có Release sẽ được bỏ qua, tránh thay thế bản người dùng đang tải.

1. Giải nén Source. Đưa **nội dung bên trong** `NXT_Retro_File_v1.1_Source` vào gốc repository, để `.github`, `release.json`, `src`, `worker`, `tools` nằm ngay ở gốc. Phải bao gồm thư mục `.github`.
2. Dùng GitHub Desktop hoặc git để commit/push lên nhánh **main**. Nguồn MuPDF đi kèm khá lớn nên nên dùng git thay vì kéo toàn bộ mã qua trang upload web.
3. Trong GitHub → **Actions**, bật workflow nếu GitHub yêu cầu. Workflow dùng `github.token` với quyền `contents: write`; không cần chép token vào ứng dụng.
4. Bản sau chỉ cần sửa mã và cập nhật `release.json`: `version`, `date`, danh sách `changes`, `notes`. Ví dụ:

```json
{
  "version": "1.2",
  "date": "2026-12-01",
  "changes": [
    "Sửa lỗi cụ thể xảy ra khi…",
    "Thêm chức năng…; mở tại…"
  ],
  "notes": ["Lưu ý cho người cập nhật nếu có."]
}
```

5. Commit/push lên main. Theo dõi Actions cho đến khi thành công, rồi kiểm tra Release `v1.2`, mô tả và đủ 5 gói. Có thể chạy lại qua **Actions → Build and publish NXT Retro File → Run workflow** nếu lần trước lỗi trước khi tạo Release.

Nếu upload/publish bị gián đoạn sau khi draft đã được tạo: xóa draft chưa phát hành rồi chạy lại workflow. Workflow không tự ghi đè Release/draft đã tồn tại. Không xóa bản đang được người dùng dùng làm nguồn tải.

Workflow đã được chuẩn bị trong mã nguồn; lần chạy thực tế trên tài khoản GitHub cần được xác nhận trong Actions. Các gói đi kèm có kết quả kiểm tra cục bộ trong `docs` và `validation.json`.

## Sử dụng trên máy

- **A:** kiểm tra; khi gói đã sẵn sàng thì mở xác nhận cài.
- **↑/↓:** cuộn nội dung thay đổi; **L1/R1:** chuyển trang. Số dòng cho biết vị trí đang đọc. Ghi chú quá 128 KiB bị từ chối rõ ràng, không cắt âm thầm.
- **Y:** tải bản mới đúng ROM; có tiến độ dung lượng.
- **X:** hủy kiểm tra/tải/chuẩn bị. Tải chưa được xác nhận cài không thay tệp ứng dụng.
- **B:** quay lại. Rời màn hình OTA không tự hủy tải đang chạy.
- Khi xác nhận cài, app dừng worker, sao lưu và thay các tệp thuộc gói rồi mở lại. Cần hoàn tất/hủy các tác vụ chép, di chuyển hoặc yêu cầu Wi-Fi trước khi cài. Giữ máy bật trong lúc cài.

Dữ liệu cá nhân trong `data` giữ tại chỗ. Nếu giao dịch thay tệp bị gián đoạn, helper dùng nhật ký để phục hồi trước lần mở tiếp theo. Nhật ký: `data/ota/install.log`, `data/ota/result.json`, `data/launch.log`. Bản sao tệp ứng dụng nằm trong `data/ota/backup`; không xóa khi cập nhật/phục hồi đang diễn ra.

Nếu chưa có repo/Release, ứng dụng báo chưa có bản phát hành. Nếu sai SHA-256, sai ROM, sai kiến trúc hoặc thiếu nội dung thay đổi thì không cài. Nguồn OTA là repo Public, chỉ dùng bản ổn định; không có cơ chế đăng nhập vào repo Private trong app.

## Tác giả và donate

**Nguyễn Xuân Thông** · email **nxthong1401@gmail.com** · Zalo **0339838267**.

**MoMo: 0339838267**. Mục **Thông tin & Donate** dùng nguyên ảnh QR ngân hàng do tác giả cung cấp. **L1/R1** chuyển thông tin/donate, **X** phóng/thu QR.
