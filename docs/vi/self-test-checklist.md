# Danh sách tự kiểm tra

Danh sách kiểm tra thủ công các tính năng của Termote trước khi phát hành.

## Chuẩn bị

- [ ] Đã cài tmux (macOS/Linux)
- [ ] Đã cài psmux (Windows)
- [ ] Đã cài herdr (chỉ khi test backend Herdr ở chế độ native; image container có sẵn herdr)
- [ ] Đã cài zellij 0.45.0+ (chỉ khi test backend Zellij ở chế độ native Linux/macOS; image container có sẵn zellij)
- [ ] Go 1.27.5+ (để build native; Go cũ hơn tự tải bản này khi `GOTOOLCHAIN` là `auto`)
- [ ] Node.js 22.22+ hoặc 24.15+ & pnpm (để build PWA)
- [ ] Docker hoặc Podman (cho chế độ container)
- [ ] Thiết bị di động hoặc trình giả lập (để test cử chỉ)

---

## Cài đặt

### Trình cài đặt

- [ ] `curl -fsSL https://termote.ohnice.app/install.sh | sh` chạy xong không lỗi (Linux/macOS)
- [ ] `irm https://termote.ohnice.app/install.ps1 | iex` chạy xong không lỗi (Windows)
- [ ] Chỉ cần curl/tar/sha256sum (hoặc PowerShell trên Windows); không hỏi sudo hay quyền quản trị
- [ ] Trình cài đặt đối chiếu gói tải về với `.sha256`; gói bị hỏng thì bị từ chối, không cài
- [ ] Trình cài đặt lấy bản ổn định mới nhất đã phát hành (từ 1.0 trở lên), bỏ qua bản 0.x, bản thử nghiệm
      (`pre-release`) và bản nháp mà release-please mới chỉ đẩy tag
- [ ] Đặt `TERMOTE_VERSION=X.Y.Z` (hoặc `-rc.N`) thì cài đúng phiên bản đó, kể cả để thay một bản đang hỏng
- [ ] Chạy lại trình cài đặt trên máy đã cài thì nó in `termote update` và không đổi gì
- [ ] Cài xong, trình cài đặt không tự khởi động server mà chỉ in `termote start`

### Chế độ native (macOS/Linux)

- [ ] `termote start` chạy xong không lỗi
- [ ] Dịch vụ đã được đăng ký (systemd user unit trên Linux có systemd của người dùng, tiến trình
      chạy tách rời + file PID trên WSL2 không có systemd đó, launchd agent trên macOS)
- [ ] Tiến trình đang chạy: `pgrep -f "termote serve"`
- [ ] Mở được PWA tại <http://127.0.0.1:7680>
- [ ] Sau `termote stop`, đăng nhập lại (hoặc `loginctl enable-linger`/khởi động lại máy) thì server chạy lại
- [ ] Chưa có config, máy có hc và tmux, core của hc đang dừng và Herdr không chạy: `termote start` trong terminal hỏi backend, hc đứng đầu;
      nhấn Enter thì dùng hc, in "Starting herdr-core..." và `termote status` báo `ok` dù chưa mở trang nào. Khởi động
      lần đầu như vậy từ ứng dụng desktop cũng mở được terminal ngay lần đầu
- [ ] Chưa có config, máy có hc và tmux: `termote start --no-auth` chạy trên tmux
- [ ] Máy chưa có backend nào: `termote backend list` cho biết như vậy mà không báo lỗi; `termote backend install hc` nói rõ sẽ cài gì
      rồi hỏi; sau khi đồng ý, `termote start` trong cùng terminal đó tìm thấy hc, và sau khi khởi động lại máy vẫn mở được terminal
- [ ] Đang dùng tmux (psmux, Zellij) với hai workspace, một lần chia pane và một chương trình đang chạy: `termote backend switch hc`
      liệt kê chúng cùng chương trình đó, hỏi, rồi trình duyệt mở ra đúng các workspace, tab, thư mục và cách chia pane. Chạy
      `termote backend switch tmux` thì chương trình vẫn đang chạy. Chạy lại lệnh đầu thì không có gì bị tạo trùng
- [ ] Như trên, với một Claude Code đang rảnh (đang giữ một việc) và một Claude Code đang làm việc: `termote backend switch hc --agents`
      cho biết agent nào chuyển theo và vì sao agent kia ở lại; agent đang rảnh tiếp tục hội thoại trong đúng tab đó, việc của nó cũng theo sang,
      và khi quay lại với `--agents` thì nó về pane cũ
- [ ] Ứng dụng desktop đang dùng tmux: Cài đặt > Termote trên máy này > **Chuyển sang herdr-core…** hỏi bằng hộp thoại của hệ điều
      hành, chuyển, rồi hiện **Quay lại tmux…**. Trên trình duyệt, Cài đặt > Giới thiệu hiện lệnh để sao chép
- [ ] Ứng dụng desktop, máy chưa có Termote lẫn backend: bấm **Cài Termote** là dùng được terminal ngay, không phải tự mở cửa sổ terminal nào.
      Có Termote nhưng chưa có backend: **Cài herdr-core và khởi động** (trên Windows ARM là Herdr) cũng vậy
- [ ] Ứng dụng desktop, ngắt mạng: trang cài đặt cho biết lỗi gì, kèm **Thử lại** và các lựa chọn khác

### Chế độ native (Windows)

- [ ] `termote start` chạy xong không lỗi
- [ ] Scheduled Task `Termote` đã được đăng ký, chạy ẩn qua `wscript` (không hỏi quyền quản trị)
- [ ] psmux + Termote đang chạy
- [ ] Mở được PWA tại <http://127.0.0.1:7690>

### Chế độ native + Herdr (Linux)

- [ ] `termote start --mux herdr` chạy xong không lỗi (có herdr trong `PATH`)
- [ ] `curl 127.0.0.1:7680/api/mux/health` trả về `"backend":"herdr"`
- [ ] Khởi động lại máy (hoặc chạy `herdr server stop`), rồi mở PWA ở một tab đầy đủ khi Herdr chưa chạy: sau khoảng
      15 s chờ Herdr khởi động và một chu kỳ poll 5 s, các workspace hiện lại, không có tab thừa;
      `herdr status server` báo đang chạy, `termote logs all` có `herdr-autostart.log`. `termote stop` không tắt
      Herdr; thiết bị chỉ xem (ghép cặp bằng `--role view`) không làm Herdr khởi động
- [ ] `--mux herdr --no-auth` bị từ chối nếu không kèm `--allow-herdr-no-auth`
- [ ] PWA liệt kê đúng các workspace/tab/pane như `herdr pane list`
- [ ] Chọn tab hoặc pane trên PWA thì Herdr trên máy tính vẫn ở nguyên tab đang mở
- [ ] Máy tính, một tab có 2 pane cạnh nhau: mở chế độ xem Chat ở pane 2, quay về terminal ở pane 1, rồi bấm vào
      pane 2: gõ được ngay vào terminal của pane 2, chế độ xem Chat không tự mở lại
- [ ] Nhãn trạng thái agent đổi trong vòng một `pollInterval` sau khi `herdr` báo trạng thái mới
- [ ] Máy tính, đang ở chế độ xem Terminal: chạy `claude` trong một pane rồi thoát bằng `/exit`, nút Chat vẫn còn
      trên thanh tiêu đề suốt lúc đó. Nếu đang ở chế độ xem Chat thì `/exit` không đưa về terminal mà hiện bảng khởi
      động
- [ ] Gõ từ PWA vào pane Herdr thì chữ hiện đúng thứ tự, không lẫn vào nhau
- [ ] Khi công tắc co giãn đang tắt, cỡ chữ 14 trông như trước; mỗi lần bấm nút tăng, chữ to thêm 1px. Trên điện
      thoại, pane lớn hơn màn hình thì kéo được theo cả hai chiều
- [ ] Bật Cài đặt → Terminal → **Co giãn pane herdr theo thiết bị này** (chỉ trên workspace thử): `stty size` trong
      pane báo đúng kích thước của PWA ở cỡ chữ đã chọn, và đổi theo cỡ chữ; trên máy tính vẫn gõ được
- [ ] Ẩn tab PWA thì trong vòng một giây pane trở về kích thước của máy tính; mở lại tab thì pane lại theo kích
      thước của PWA
- [ ] Mở chế độ xem Chat thì pane trở về kích thước của máy tính. Lúc này một hộp thoại cao của Claude Code (câu hỏi
      multiSelect có mô tả) hiện thành một thẻ đứng yên. Quay lại terminal thì pane lại theo kích thước của PWA
- [ ] Đổi kích thước pane trên máy tính trong lúc pane đang theo kích thước của PWA, rồi ẩn PWA: PWA hiện đúng kích
      thước mới của máy tính
- [ ] Hai trình duyệt cùng bật công tắc: pane theo kích thước của trình duyệt mở ra sau cùng; trình duyệt kia có
      thông báo và vẫn thấy pane
- [ ] Tắt mạng trên điện thoại khi pane đang theo kích thước của nó: khoảng 30 giây sau, pane trở về kích thước của
      máy tính
- [ ] Chạy `kill -9` với server khi pane đang theo kích thước của PWA: pane trở về kích thước của máy tính

### Chế độ native + Herdr (Windows)

- [ ] `termote start --mux herdr` chạy xong không lỗi (có `herdr.exe` trong `PATH`)
- [ ] `curl 127.0.0.1:7690/api/mux/health` trả về `"backend":"herdr"` (named pipe của `%APPDATA%\herdr\herdr.sock`)
- [ ] Lúc Herdr chưa chạy, mở PWA ở một tab đầy đủ thì `herdr server` khởi động mà không mở cửa sổ console nào; nó vẫn chạy sau `schtasks /End /tn Termote` và `termote stop` (cờ tạo tiến trình chưa được kiểm trên máy thật)
- [ ] Khi có cả psmux và Herdr, lần `termote start` đầu tiên nhận ra Herdr và hỏi (không có terminal thì chọn psmux)
- [ ] Stream, gõ phím, dán, cuộn và nhãn trạng thái agent chạy như trên Linux
- [ ] Đổi kích thước pane trong Herdr (chia, phóng to) thì `observe` chạy lại với kích thước mới
- [ ] `observe` khởi động từ Scheduled Task không mở cửa sổ console nào
- [ ] Sau `termote stop`, và sau `Stop-Process -Force` với server,
      `Get-CimInstance Win32_Process -Filter "Name='herdr.exe'"` không còn `terminal session observe`
      hay `terminal session control`
- [ ] Dừng một stream khi pane đang theo kích thước của nó: pane trở về kích thước của máy tính

### Chế độ native + Zellij (Linux/macOS)

- [ ] `termote start --mux zellij` chạy xong không lỗi (có zellij 0.45.0+ trong `PATH`); trên Windows
      lệnh bị từ chối trước khi lưu bất cứ thứ gì
- [ ] `curl 127.0.0.1:7680/api/mux/health` trả về `"backend":"zellij"`
- [ ] PWA liệt kê đúng các phiên/tab/pane như `zellij list-sessions` và thanh tab của chính Zellij
      (không có pane plugin, không có phiên EXITED)
- [ ] Gõ vào một pane từ PWA thì chữ vào đúng pane đó
- [ ] Đang mở phiên đó bằng Zellij trên máy tính, đổi tab trên điện thoại: Zellij trên máy tính vẫn ở nguyên tab cũ
- [ ] Ctrl P trên thanh công cụ gọi lại lịch sử shell (client của Termote ở chế độ `locked`)
- [ ] Tạo tab mới trong một phiên đang mở ở terminal (hoặc Termote) thì được; trong phiên không ai
      mở thì hiện "Hãy mở phiên Zellij này trong một terminal (hoặc trong Termote) trước khi thêm tab"
- [ ] Đổi tên và đóng được một phiên không phải mặc định; không đổi tên được `main`
- [ ] Chọn chữ hiện lịch sử của pane
- [ ] File mở đúng thư mục của pane
- [ ] Chế độ xem Chat chạy được với Claude Code trong một pane Zellij
- [ ] Thiết bị chỉ xem thấy màn hình của pane, không gõ được

### Chế độ container

- [ ] `termote container up` chạy xong không lỗi
- [ ] Container đang chạy: `docker ps | grep termote` (hoặc `podman ps`)
- [ ] Mở được PWA tại <http://127.0.0.1:7680>
- [ ] Lần `container up` đầu tiên không có `--mux`: có terminal thì hỏi tmux/herdr/zellij, không có thì dùng tmux
- [ ] `container up --mux herdr`: PWA hiện workspace `main`; gõ phím, đổi kích thước, tạo/đổi tên/đóng tab đều chạy
- [ ] `container up --mux zellij`: PWA hiện phiên `main`; gõ phím, tạo/đổi tên/đóng tab đều chạy
- [ ] `container up` không kèm cờ thì giữ backend đã lưu; `--mux tmux` chuyển lại tmux
- [ ] `container up --mux herdr --no-auth` bị từ chối nếu không kèm `--allow-herdr-no-auth`
- [ ] Claude Code chạy trong một pane của container thì nhãn trạng thái agent đổi theo
- [ ] Mật khẩu và danh sách Host cho phép được truyền vào container bằng `-e`, giá trị lấy từ môi trường của chính
      CLI: `docker inspect termote` không có `--env-file`, cũng không có file bí mật nào gắn vào container
- [ ] Podman rootless chạy với `--userns=keep-id`; Docker rootless chạy không kèm `--user`
- [ ] `--workspace <dir>` gắn đúng thư mục đó vào `/workspace` bằng `--mount`
- [ ] Chạy từ thư mục mã nguồn, `container up --build` tự build `termote:local` chứ không kéo image về
- [ ] Khi một server native đã chiếm cổng, `container up` từ chối và gợi ý cách xử lý
- [ ] `container down` / `container logs [-f]` / `container status` chạy được
- [ ] `container up` chỉ truyền hash của chính container (`TERMOTE_PASS_HASH`, không có `TERMOTE_PASS`), và
      mật khẩu của container không đăng nhập được vào server native
- [ ] `termote status`, `devices`, `pair`, `signins` và `url --open` tới được container qua
      `socket-request` (không cần mật khẩu); nếu container chạy image cũ, các lệnh này nhắc chạy
      `termote container up`
- [ ] Với cấu hình do phiên bản cũ lưu (container chưa có mật khẩu riêng), `container up` đặt mật khẩu
      container mới, báo một lần, và giữ nguyên mật khẩu native
- [ ] `container up --fresh` chỉ đổi mật khẩu của container, `start --fresh` chỉ đổi mật khẩu native
- [ ] Dùng `--no-auth` ở phía nào thì mật khẩu đã lưu của phía đó vẫn còn, không bị xóa
- [ ] `termote show-password` không hiện mật khẩu nào, chỉ nhắc dùng `termote restart --fresh`/`--password-stdin`
      rồi thoát với mã 1

### Tùy chọn (`start` và `container up`)

- [ ] Cờ `--lan` mở truy cập qua LAN (test từ thiết bị khác); IP LAN đổi thì vào bằng IP mới vẫn được
- [ ] `--no-auth` tắt basic auth
- [ ] `--port <port>` đổi cổng đúng
- [ ] `--tailscale <host[:port]>` cấu hình Tailscale HTTPS và thêm tên đó vào danh sách Host cho
      phép, không cần `sudo`
- [ ] Cổng HTTPS đang dùng cho thứ khác (ví dụ chế độ còn lại) thì lệnh từ chối
- [ ] `--fresh` buộc tạo mật khẩu mới (bỏ qua mật khẩu đã lưu)
- [ ] `--allow-host <name>` thêm tên vào danh sách Host cho phép và lưu lại. Request có header `Host` ngoài danh
      sách nhận 403 kèm lời nhắc xem `termote logs`; tên cờ cần dùng chỉ ghi trong log của server, không ghi trong
      phản hồi 403
- [ ] `--remove-host <name>` bỏ một tên đã cho phép trước đó
- [ ] Vào Termote bằng tên máy hoặc IP LAN chưa cho phép thì nhận 403; thêm tên đó bằng `--allow-host` thì vào được
- [ ] `--allow-path ~/notes` lưu lại thư mục đó, và File hiện nó trong Place; lần `start` sau không kèm cờ vẫn còn;
      `--remove-path ~/notes` thì gỡ ra
- [ ] `--allow-path` từ chối `~`, `/`, `~/.ssh`, `~/.local`, symlink trỏ vào `~/.ssh` và thư mục `.git`: lệnh báo lý
      do và không lưu gì. `~/.config/fish` thì dùng được
- [ ] Lưu một thư mục rồi xóa nó khỏi đĩa: `start` báo đã bỏ qua thư mục đó, kèm lệnh `--remove-path` để gỡ
- [ ] Trong một Place: duyệt, mở, sửa rồi lưu, tìm file và tìm nội dung, tạo file, đổi tên, xóa rồi Hoàn tác, tải
      xuống và dán ảnh đều chỉ tác động trong thư mục đó; không mở được symlink trỏ ra ngoài
- [ ] Thiết bị chỉ xem không thấy Place; Thay đổi vẫn hiện repo của pane
- [ ] `container up --allow-path ~/notes`: Place đó hiện trong container, sửa file ở đó thì file trên máy host đổi
      theo
- [ ] Bản 1.0 không có cờ `--ttyd` và không có tên tham số PowerShell dạng `-Flag`
- [ ] Để một chương trình khác giữ cổng mặc định rồi chạy `termote start`: lệnh in ra
      `Port 7680 is in use; using 17680. Pin one with --port <port>` (trên Windows là 7690 và 17690); những
      lần khởi động sau vẫn dùng cổng mới này
- [ ] Chọn đích danh một cổng đang bận bằng `--port <n>` thì lệnh từ chối chứ không tự tìm cổng khác; muốn
      Termote lại được tự đổi cổng thì dùng `--port auto`; đã có `--cloudflare` hoặc `--proxy-client-header`
      thì cổng luôn giữ nguyên
- [ ] Khi cổng đang bận, `termote start --dry-run --json` trả về `portMoved` và `previousPort` nhưng không lưu gì

### Lưu cấu hình

- [ ] Chỉ lưu hash argon2id của mật khẩu (`TERMOTE_PASS_HASH`; Windows là `PassHash`)
- [ ] Cấu hình lưu từ trước khi có hash vẫn đăng nhập được; `start` đổi sang hash ngay (và xóa `secret`), còn
      `serve` đang chạy thì đổi sau 10 phút; các thiết bị đã ghép phải ghép lại một lần
- [ ] Khi cấu hình đã có hash, `update --version` không chịu xuống bản dưới 2.50.0, trừ khi thêm `--force`
- [ ] File cấu hình có quyền 600 (Unix)
- [ ] Cấu hình đã lưu được dùng lại khi khởi động lại (cổng, LAN, auth, mux, danh sách Host cho phép, Tailscale, workspace)
- [ ] Mật khẩu mới chỉ in một lần, và chỉ khi chạy trong terminal; nếu output đi qua pipe thì chỉ in tên đăng nhập
      và các lệnh cần chạy

### Lệnh nặng

- [ ] Trước hết chạy `termote gate config`, ghi lại giá trị của `slots` và nguồn của nó: bạn tự đặt (`user`) hay mặc định (`default`)
- [ ] Bảng Server có mục **Lệnh nặng**: sau khi đặt `termote gate config set slots 2`, chạy hai lệnh `termote gate -- sleep 60` (Windows:
      `termote gate -- powershell -NoProfile -Command "Start-Sleep 60"`) thì cả hai chạy, lệnh thứ ba chờ suất; thiết bị
      chỉ xem chỉ thấy số lượng. **Các máy khác** cũng cho biết như vậy về từng máy chưa bị vô hiệu hóa, máy ngoại tuyến không
      làm các máy còn lại phải đợi
- [ ] Khi lệnh thứ ba đang chờ, chạm vào số suất đang dùng trong **Lệnh nặng**, chọn 3 rồi lưu: lệnh đó chạy ngay, và
      `termote gate config get slots` in ra 3; bấm **Dùng mặc định** rồi lưu thì số suất về
      mặc định của máy. Trên server tắt đăng nhập, khối này chỉ hiện lệnh cần chạy
- [ ] `termote gate status --all-machines` liệt kê máy này và mọi máy khác, kèm lý do nếu máy nào không trả lời
- [ ] Sau khi chạy `termote gate config unset slots`, `termote gate config get slots` in ra số suất theo máy: cứ 4 CPU
      và 6 GB RAM được một suất, lấy số nhỏ hơn, từ 2 đến 6 (2 nếu Termote không đọc được một trong hai). Nếu số đã ghi lại là do bạn tự đặt thì đặt lại số đó
- [ ] `termote gate advise` cho biết nên tăng, giảm hay giữ số suất, hoặc vì sao chưa kết luận được, kèm số liệu; sau đó
      `termote gate config get slots` vẫn in ra số cũ
- [ ] Khi ba lệnh trên đã chạy xong, `termote gate caches` liệt kê cache của các công cụ kèm dung lượng; `termote gate caches clean` hỏi từng cache, bấm
      Enter, Ctrl-C hay Ctrl-D thì không dọn gì

### Gỡ cài đặt

- [ ] `termote uninstall` dừng dịch vụ, gỡ phần đăng ký, lệnh `termote`, thư mục cài đặt và các ảnh
      đã tải lên, nhưng giữ cấu hình và log đã lưu (in ra cả hai đường dẫn)
- [ ] `termote uninstall` xóa `~/.cache/termote/start-prompts` và skill do `skills install` ghi
      (`~/.claude/skills/termote-orchestrator`), còn thư mục trùng tên do bạn tự tạo thì giữ nguyên
- [ ] Khi có worktree do `agents start --worktree` tạo, `termote uninstall` (cả `--purge`) giữ
      `~/.termote/worktrees` và in đường dẫn của nó
- [ ] Khi `termote gate watch --detach` đang chạy, `termote uninstall` dừng nó và xóa thư mục của gate trong thư mục
      trạng thái
- [ ] `termote uninstall --purge` xóa luôn cấu hình và log; mục Uninstall trong menu hỏi trước
- [ ] Windows: sau khi `termote uninstall` kết thúc, `%LOCALAPPDATA%\termote` chỉ còn `state\` (không còn gì nếu
      dùng `--purge`), và không in ra `The system cannot find the path specified.`

### Link/Unlink

- [ ] `termote link` tạo lệnh trong `~/.local/bin` (trình cài đặt đã thêm thư mục này vào PATH)
- [ ] `termote help` chạy được sau khi link
- [ ] `termote unlink` xóa lệnh đó

### Cập nhật

- [ ] `termote update` cập nhật lên bản ổn định mới nhất (từ 1.0 trở lên)
- [ ] `termote update --version X.Y.Z` cố định một phiên bản
- [ ] `termote update --force` cài lại phiên bản hiện tại
- [ ] Trong terminal, phần trăm tải hiện trên một dòng; `termote update --force | cat` thì không hiện phần trăm
- [ ] Cập nhật giữ nguyên cấu hình đã lưu (cổng, LAN, auth, mux, danh sách Host cho phép, Tailscale)
- [ ] Bản mới khởi động lên và health check đạt thì được giữ lại; không đạt thì `current` trỏ về phiên bản trước và
      phiên bản đó chạy lại
- [ ] `termote update` từ chối khi chạy từ thư mục mã nguồn, hoặc khi file thực thi không phải do trình cài đặt cài
- [ ] Không có `--version` thì từ chối bản cũ hơn bản đang chạy (trừ khi đang ở bản thử nghiệm); có `--version` thì
      cảnh báo khi hạ phiên bản; bỏ qua cài lại nếu đã đúng phiên bản đích
- [ ] Trong `versions/` chỉ giữ phiên bản hiện tại và phiên bản trước đó
- [ ] Gõ `termote update` ngay trong một pane của Termote vẫn chạy xong (lệnh không làm tắt pane đang chạy nó)

### Lệnh CLI khác

- [ ] `termote status` (bí danh `health`) báo đúng những gì server đang chạy trả lời
- [ ] `termote logs` hiện log dịch vụ
- [ ] `termote version` hiện phiên bản đã cài
- [ ] `termote logs client` in log debug giao diện, phần cũ trong file `.1` in trước, bỏ những dòng đã quá 7 ngày;
      `termote logs clean` xóa sạch nội dung cả hai file
- [ ] Xóa file thực thi mà dịch vụ đang dùng (ví dụ xóa thư mục mã nguồn chứa nó) rồi chạy `termote restart`, có
      hoặc không có `--dry-run`: lệnh từ chối, bảo chạy `termote start`, và mọi thứ vẫn như cũ
- [ ] Khi server không khởi động được, lệnh cho biết nguyên nhân theo systemd và chỉ in những dòng log mới ghi trong
      lần khởi động đó

---

## Tính năng PWA

### Cơ bản

- [ ] PWA tải lên mà console không có lỗi
- [ ] Terminal kết nối qua WebSocket `/api/mux/stream`
- [ ] Terminal hiển thị đúng
- [ ] Gõ phím thì chữ vào terminal
- [ ] Kết quả của lệnh hiện trong terminal
- [ ] Màu terminal hợp với theme tối
- [ ] Màu terminal hợp với theme sáng
- [ ] Đổi theme không làm terminal kết nối lại
- [ ] Theme terminal vẫn đúng sau khi tải lại trang (F5)
- [ ] Đổi kích thước cửa sổ/panel thì PTY đổi theo (`stty size` trong terminal khớp)
- [ ] Tắt shell trong terminal thì hiện khung báo shell đã thoát và cách kết nối lại
- [ ] Kết nối lại sau khi rớt mạng thì quay về đúng pane cũ, không mất phần lịch sử cuộn mà backend còn giữ
- [ ] Máy tính: danh sách icon hiển thị đúng (không vỡ bố cục)
- [ ] Trang Giới thiệu hiển thị đẹp ở theme tối
- [ ] Menu "Tùy chọn khác" (⋯) mở được từ thanh tiêu đề trên điện thoại và máy tính
- [ ] "Xóa cache và tải lại" trong menu Tùy chọn khác chạy đúng (hủy đăng ký SW, xóa cache, xóa các tab File/Thay đổi và bản nháp đã giữ, kết thúc phiên đăng nhập trên server, tải lại trang)
- [ ] Khi bật đăng nhập, "Đăng xuất" trong menu Tùy chọn khác mở trang đăng nhập, và phiên đăng nhập cũ không còn dùng được (tải lại trang thì phải đăng nhập lại); khi tắt đăng nhập (`--no-auth`) thì mục này không hiện
- [ ] Đang mở vài tab File, có bản nháp chưa lưu, một workspace đã ẩn, vài tab đã đổi tên và lịch sử lệnh thì bấm Đăng xuất, rồi đăng nhập lại trên cùng trình duyệt: mọi thứ vẫn còn nguyên; tab khác của ứng dụng đang mở cũng không xóa mất gì
- [ ] "Đăng xuất và xóa dữ liệu trên thiết bị này" (và "Xóa cache và tải lại"): đăng nhập lại thì tab File, bản nháp, tên tab, các workspace đã ẩn và lịch sử lệnh đều không còn, ở mọi tab của ứng dụng; tab nào còn ở trang đăng nhập từ lần Đăng xuất thường trước đó thì sau khi đăng nhập lại cũng không còn bản nháp Chat hay nhận xét review cũ

### Chỉ báo kết nối

- [ ] Hiện trạng thái "Đang kết nối..." (chấm vàng nhấp nháy) khi vừa tải trang
- [ ] Hiện trạng thái "Đã kết nối" (chấm xanh lá, icon Wifi) khi đang hoạt động
- [ ] Hiện trạng thái "Mất kết nối" (chấm đỏ, icon WifiOff) khi không tới được server suốt khoảng 4 giây
- [ ] `termote restart` hiện "Đang kết nối..." rồi "Đã kết nối", không hiện "Mất kết nối"
- [ ] Khi mất kết nối, bấm vào chỉ báo thì kết nối lại

### Thông báo toast

- [ ] Toast hiện khi lỗi clipboard, dán thất bại, có bản cập nhật
- [ ] Tự tắt sau khoảng 4 giây
- [ ] Hiện gần mép trên, không che thanh công cụ, màu theo loại thông báo (`info`, `success`, `warning`, `danger`)

### Cài đặt

- [ ] Cài đặt mở từ menu Tùy chọn khác (⋯): bảng toàn màn hình trên điện thoại, hộp thoại hai cột có cột nhóm bên trái trên máy tính
- [ ] Có đủ các nhóm: Giao diện, Thanh bên & tab, Chat, Terminal, Bàn phím, Thông báo, File; dưới tiêu
      đề Agent có Mức sử dụng; Dữ liệu ở cuối, sau nó là Giới thiệu khi có màn hình chào hoặc hướng dẫn nhanh
- [ ] Kiểu giao diện (Trung tính, Terminal, Theo hệ thống) áp dụng ngay và vẫn giữ sau khi tải lại
- [ ] Escape đóng Cài đặt, Trợ giúp và cử chỉ, và Giới thiệu
- [ ] "Cách gửi chữ từ ô nhập" chạy đúng với cả hai lựa chọn ("Chỉ gửi chữ" / "Gửi + Enter")
- [ ] "Nút Dán lấy nội dung từ" chạy đúng với cả hai lựa chọn ("Clipboard hệ thống", và "Buffer của tmux" trên tmux
      hoặc "Buffer của phiên" ở backend khác)
- [ ] Công tắc "Luôn mở rộng thanh phím" chạy đúng
- [ ] Công tắc "Tắt menu chuột phải" chạy đúng
- [ ] Công tắc "Hiện tab phiên" chạy đúng (máy tính)
- [ ] Ô chọn "Chu kỳ cập nhật danh sách phiên" chạy đúng (3 giây đến 5 phút)
- [ ] Nút "Kiểm tra cập nhật" chạy đúng
- [ ] Trong Giới thiệu có "Hiện màn hình chào" và "Xem hướng dẫn nhanh"
- [ ] Ngôn ngữ: Tự động / English / Tiếng Việt; chọn xong cả ứng dụng đổi ngay, không phải tải lại, `<html lang>`
      đổi theo
- [ ] Thiết bị đã lưu `language: 'vi'` từ trước thấy banner tiếng Việt; bấm "Đã hiểu" hoặc "Chuyển về English" thì
      banner không hiện nữa; để Tự động trên trình duyệt tiếng Việt thì không có banner
- [ ] Nút xóa lịch sử chạy đúng
- [ ] Các tùy chọn vẫn giữ sau khi tải lại trang
- [ ] Bình thường không thấy lời giải thích của từng dòng. Để yên chuột trên một dòng, hoặc nhấn Tab tới dòng đó, thì
      lời giải thích hiện trong một thẻ ngay trên tên; rê sang dòng kế tiếp thì thẻ của dòng đó hiện ngay. Nhấn
      Escape chỉ đóng thẻ, Cài đặt vẫn mở
- [ ] Trên điện thoại, chạm vào tên một dòng để xem lời giải thích bên dưới, chạm lần nữa để ẩn, bàn phím không bật
      lên. Tìm một từ chỉ có trong lời giải thích thì dòng đó hiện ra kèm lời giải thích
- [ ] Trên cửa sổ rộng từ 1280 px, hộp thoại Cài đặt rộng tối đa 1152×768; trên điện thoại, Cài đặt vẫn chiếm cả màn hình

### Mạng LAN

Chạy native với `--lan`.

- [ ] Ở mạng chưa tin cậy, banner dưới thanh trên cùng có Tin cậy mạng này, Tắt LAN và Để sau; khi chạy `--no-auth` và không bật chặn,
      banner màu đỏ và không có Để sau
- [ ] Bấm Tin cậy mạng này thì banner ẩn trên mọi thiết bị; bấm Để sau thì chỉ ẩn trong tab đó, tải lại trang vẫn ẩn,
      cho tới khi máy sang mạng khác
- [ ] Cài đặt → Mạng LAN liệt kê các mạng tin cậy và đánh dấu mạng đang dùng; trong tab chưa bấm
      Để sau, bấm Bỏ tin cậy thì banner hiện lại
- [ ] Trên điện thoại, bật Chặn thiết bị khác ở mạng lạ sẽ hỏi trước nếu có thể làm điện thoại mất kết nối; kết nối bị
      đóng vì thay đổi đó được báo đúng như vậy, không báo lỗi
- [ ] Khi đang bật chặn, bấm Tin cậy mạng này thì thông báo cho biết thiết bị thuộc dải mạng nào kết nối được; Cài đặt →
      Mạng LAN và `termote network` cũng cho biết như vậy, máy ở nhiều mạng thì nêu đủ từng dải; khi tắt chặn thì không
      nơi nào hiện thông tin này
- [ ] Không có `--lan`, trong container, hoặc trên thiết bị chỉ xem: không có cả banner lẫn nhóm này
- [ ] Ứng dụng desktop: khi bật LAN, hộp thoại nói các mạng đang dùng sẽ được tin cậy, và sau đó không có banner

### Chế độ màu và theme

- [ ] Theme sáng (bảng màu sáng kiểu GitHub)
- [ ] Theme tối (bảng màu tối kiểu Monokai)
- [ ] Chế độ Theo hệ thống (theo cài đặt của hệ điều hành)
- [ ] Chế độ màu (Sáng / Tối / Theo hệ thống) nằm trong Cài đặt → Giao diện và trong Bảng lệnh, không nằm trong menu Tùy chọn khác
- [ ] Chế độ màu nào cũng chạy đúng với mọi kiểu giao diện
- [ ] Theme chọn ở Cài đặt → Giao diện → Theme tối đổi màu ứng dụng, terminal và code ngay, và chỉ ở chế độ tối; chọn
      Theo kiểu giao diện thì trở về màu của kiểu
- [ ] Trên điện thoại, theme của chế độ không hiển thị thu gọn còn tên, chạm vào thì mở ra
- [ ] Theme của bạn: tải file mẫu, sửa rồi nhập qua hộp xem trước thì theme được dùng ngay và vẫn còn sau khi tải lại; màu
      viết sai thì báo đúng tên trường; trùng tên thì hỏi có thay không; xóa theme thì trở về Theo kiểu giao diện
- [ ] Khi hệ điều hành bật giảm chuyển động, các hiệu ứng động tắt
- [ ] Chế độ màu và theme vẫn giữ sau khi tải lại

### Cài đặt PWA/Offline

- [ ] Cài được PWA ra màn hình chính (điện thoại/máy tính)
- [ ] Service worker đã được đăng ký
- [ ] Khi mất mạng, khung ứng dụng vẫn hiện từ cache

### Trợ giúp và tài liệu

- [ ] Trợ giúp có ba tab Phím tắt, Thanh phím và tmux trên máy tính; trên màn hình cảm ứng có thêm tab Cử chỉ
- [ ] Tab Cử chỉ hiện các thao tác vuốt/chụm/nhấn giữ
- [ ] Tab Thanh phím hiện mọi nút bàn phím và tổ hợp phím
- [ ] Tab tmux hiện các lệnh window/pane/copy-mode
- [ ] Phím tắt là tab đầu tiên trên máy tính, còn trên màn hình cảm ứng thì đứng ngay sau Cử chỉ. Lọc được theo tên lệnh
      hoặc theo phím; bấm "Đổi phím trong Cài đặt" thì sang Cài đặt → Phím tắt
- [ ] Đổi phím của một lệnh trong Cài đặt rồi mở lại tab này: lệnh đó có nhãn "đã đổi" và ghi kèm phím mặc định
- [ ] Nhấn `?` lúc không gõ trong terminal hay ô nhập nào thì Trợ giúp mở ra; đang ở terminal thì chỉ gõ ra dấu `?`

### Giới thiệu

- [ ] Hiện phiên bản, tác giả, giấy phép
- [ ] Các link GitHub, changelog, issue chạy đúng
- [ ] Link tài trợ (MoMo, GitHub Sponsors, Buy Me a Coffee)

### Chế độ debug giao diện

- [ ] Trong Giới thiệu, chạm nhanh bảy lần vào số phiên bản để bật (cần server native và thiết bị có quyền ghi). Thêm
      `?debug-ui` vào địa chỉ cũng bật được, bật xong thì tham số này tự biến mất khỏi địa chỉ
- [ ] Nhãn `DBG` nằm sát mép trái terminal, ở khoảng giữa theo chiều dọc và không che nút nào, trên điện thoại cầm dọc,
      cầm ngang và trên máy tính
- [ ] Nhãn `DBG` ghi thời gian còn lại, vừa gia hạn thì là 2:00. Từ menu của nhãn có thể gia hạn thêm 2 giờ kể từ lúc
      bấm, cho hiện các số đo trên trang, hoặc tắt chế độ này
- [ ] Tải lại trang, hay đóng tab rồi mở lại, chế độ này vẫn bật; đủ 2 giờ thì tự tắt
- [ ] `termote logs client` ghi mỗi sự kiện một dòng: vùng nhìn thấy đổi cỡ hoặc cuộn, bàn phím bật lên hoặc ẩn đi, con
      trỏ vào một ô nhập. Dòng nào cũng có phiên bản và pid của server cùng id của trang
- [ ] Thiết bị chỉ xem và server chạy trong container không có chế độ này; mở `?debug-ui` ở đó thì có thông báo chế độ đã
      tắt kèm lý do

---

## Quản lý phiên (3 cấp: group → tab → pane)

### Thanh bên phiên (group)

- [ ] Máy tính: thanh bên hiện sẵn; điện thoại: chip phiên trên thanh tiêu đề ("Mở danh sách phiên") mở danh sách phiên thành bảng trượt từ dưới lên, có "Phiên mới"
- [ ] Thanh bên cuộn được khi có nhiều group
- [ ] Nút thu gọn/mở rộng thanh bên chạy đúng (máy tính)
- [ ] Thanh bên thu gọn chỉ còn icon, rê chuột lên thì hiện tên (máy tính)
- [ ] Tạo phiên (tab) mới được
- [ ] Sửa tên phiên được
- [ ] Sửa icon phiên bằng bộ chọn icon (emoji)
- [ ] Sửa mô tả phiên được
- [ ] Xóa phiên được
- [ ] Bấm vào phiên thì terminal chuyển theo
- [ ] Phiên đang mở được tô sáng trong thanh bên
- [ ] Phiên vẫn còn sau khi tải lại trang
- [ ] Nhấp đúp để sửa phiên (máy tính)
- [ ] Khi có `caps.groups`, group nào cũng có tiêu đề với menu ⋯, kể cả khi chỉ có một phiên tmux
- [ ] "Tạo phiên tmux" (tmux) / "Tạo workspace" (Herdr) mở một hộp thoại; nhập tên và một thư mục
      tuyệt đối thì phiên/workspace được tạo ở đó (`tmux ls`, `herdr workspace list`), và tab đầu tiên của nó hiện ra
- [ ] Nhập sai (thư mục tương đối hoặc không tồn tại, đường dẫn là file, tên đã dùng) thì hộp thoại nói rõ lý do và
      giữ lại những gì đã gõ; để trống thư mục thì bắt đầu ở thư mục home
- [ ] Tên có `#(…)` hoặc `#{…}` hiện đúng như đã gõ trong `tmux ls` và không chạy gì
- [ ] Đổi tên trong menu ⋯ sửa tên ngay tại chỗ; phiên mặc định của tmux không có Đổi tên
- [ ] Đóng thì hỏi trước, kèm số tab; với phiên mặc định của tmux, hộp thoại nói sẽ có một phiên mới,
      trống, và các thiết bị khác bị ngắt kết nối; các thiết bị đó kết nối lại vào phiên mới
- [ ] Đóng group đang hiện thì màn hình chuyển sang group đầu tiên còn lại
- [ ] Herdr: đóng một workspace còn worktree thì hiện "Workspace này còn worktree; hãy xóa các worktree trước, hoặc đóng workspace trong Herdr"
- [ ] tmux: phiên mở bên ngoài Termote (`tmux new -s x`) hiện thành một group và đóng được

### Sắp xếp lại (tmux 3.2+, Herdr 0.8.0+ trên Linux/macOS)

Chạy Herdr với một socket và `HOME` tạm, dùng xong thì bỏ. Đừng thử trên Herdr bạn đang dùng thật.

- [ ] Máy tính: kéo một dòng tab lên trên hoặc xuống dưới một tab khác cùng group; một vạch 2 px
      cho thấy chỗ thả; `tmux list-windows` (hoặc thanh tab của Herdr) hiện thứ tự mới; bấm vẫn chọn tab
- [ ] Máy tính: focus vào một dòng tab rồi nhấn Alt+↑ hoặc Alt+↓ thì tab đó dời lên hoặc xuống, focus vẫn ở dòng của
      nó
- [ ] Máy tính: kéo một tab trên hàng tiêu đề qua một tab khác. Tab chỉ trượt ngang trong thanh tab, kéo xuống phần
      trang cũng không rời khỏi thanh; các tab bị vượt qua thì dạt sang bên nhường chỗ. Thả ra thì tab nằm ở chỗ mới
      và thanh bên có cùng thứ tự; nhấn Esc thì tab về chỗ cũ; bấm vẫn chọn tab. Thiết bị chỉ xem, hoặc tmux cũ hơn
      3.2, thì không kéo được
- [ ] Điện thoại (390×844): Dời lên/Dời xuống trong menu ⋯ của "Phiên đang mở" dời được tab ngay trên màn hình; tab
      đã ở đầu hoặc cuối group thì mục tương ứng mờ đi; vuốt vẫn hiện Sửa/Xóa
- [ ] Herdr: Dời lên/Dời xuống trong menu ⋯ của một workspace (mờ đi khi đã ở đầu hoặc cuối) và kéo tiêu đề của nó
      đều dời được workspace; thanh bên của Herdr có cùng thứ tự
- [ ] Herdr: tab sắp xếp lại ngay trong Herdr hiện cùng thứ tự trong Termote
- [ ] Group worktree của Herdr: workspace của repo di chuyển cùng các worktree của nó; worktree liên kết không có
      mục Dời, gọi thẳng route thì nhận 409 `linked_worktree`
- [ ] Group worktree của Herdr: mỗi worktree liên kết hiện thụt vào ngay dưới workspace của repo,
      kể cả worktree mở sau các workspace khác; khi workspace của repo đã đóng, các worktree của
      nó vẫn nằm cạnh nhau, không thụt vào
- [ ] Group worktree của Herdr: thu gọn workspace của repo thì các worktree của nó cũng ẩn, nhãn của nó hiện trạng
      thái cần chú ý nhất trong số các worktree đó; kéo một workspace xuống sau nó thì vạch hiện dưới worktree cuối
      cùng
- [ ] Khởi động lại Herdr: thứ tự vẫn giữ
- [ ] Không có nút sắp xếp lại khi bộ lọc agent hoặc "Phiên đang chờ lên đầu" đang bật, cũng như trên tmux cũ hơn
      3.2, psmux (Windows), Herdr cũ hơn 0.8.0 hoặc Herdr trên Windows; phiên tmux không có Dời
- [ ] Khi bộ lọc agent hoặc "Phiên đang chờ lên đầu" đang bật: dòng "Phiên đang mở" (điện thoại) và menu ⋯
      của group cho biết cần tắt gì để sắp xếp lại; ở backend không sắp xếp được thì không nói gì
- [ ] Tìm kiếm (thanh bên trên máy tính, bảng trượt trên điện thoại): bấm kính lúp thì ô tìm mở ra và gõ được ngay
      (chỉ có một phiên thì không có kính lúp); gõ một phần tên, mô tả, group, agent hoặc tiến trình thì giữ lại các
      phiên khớp, không phân biệt hoa thường và không cần dấu; group đang thu gọn có kết quả khớp thì mở ra, và thu
      lại khi xóa ô tìm; trong lúc tìm thì không kéo và không Dời được, menu ⋯ ghi "Xóa ô tìm…"; Enter mở kết quả
      đầu tiên, ↓ chuyển tới nó (máy tính); Esc xóa ô tìm, bấm lần nữa thì đóng
- [ ] Tìm kiếm khi bộ lọc agent đang bật: phiên phải khớp cả hai; "Không có phiên nào khớp" → Hiện tất cả
      xóa cả hai
- [ ] Điện thoại: bảng phiên mở ra chưa có ô tìm và không tự bật bàn phím; tìm xong đóng bảng, lần mở sau lại thấy
      cả danh sách
- [ ] tmux: bản nháp Chat và ảnh đính kèm của một window vẫn thuộc về window đó sau khi dời một window khác qua nó,
      kể cả trên thiết bị thứ hai đang mở; form Sửa đang mở vẫn ở đúng window của nó
- [ ] tmux: đóng một tab mà id đã bị dịch đi do thiết bị khác dời tab thì báo "Tab vừa thay đổi; hãy
      thử lại" và không đóng gì
- [ ] psmux: `tmux display-message -p '#{window_id}'` có in ra `@N` không (ghi kết quả vào đây)

### Worktree (Herdr 0.9.2+)

Chạy trên một Herdr riêng (`HERDR_SOCKET_PATH`, `HOME` và các thư mục XDG nằm trong một thư mục tạm; trên Windows
thêm `USERPROFILE` và `APPDATA`), hoặc trên một repo chỉ dùng để thử. Lần kiểm gần nhất trên Windows 11 (26200) với
Herdr 0.9.4 (#395).

- [ ] Menu ⋯ của workspace có Tạo worktree và Mở worktree, kể cả trên Windows (Herdr, psmux,
      herdr-core); Herdr 0.9.1 không có cả hai (`caps.worktrees` là false)
- [ ] Windows, psmux hoặc herdr-core: Xóa worktree trong lúc một trình soạn thảo ngoài Termote đang giữ
      một file trong đó thì báo có chương trình còn mở file, không xóa gì (`git worktree list` vẫn còn
      worktree đó); đóng trình soạn thảo rồi xóa lại thì thư mục bị xóa
- [ ] Tạo worktree từ HEAD hiện tại và từ một nhánh gốc khác: workspace hiện ra, được chọn và
      tiêu đề của nó hiện nhánh, trên điện thoại (390×844) và trên máy tính
- [ ] Gõ tên một nhánh đã có thì ô nhánh gốc ẩn đi ("Sẽ checkout nhánh đã có, bỏ qua nhánh gốc") và worktree dùng
      luôn nhánh đó; tên không hợp lệ (`-x`, tên có ký tự đảo chiều chữ hoặc ký tự vô hình) thì hộp thoại báo ngay,
      chưa gửi gì
- [ ] Mở worktree chỉ liệt kê worktree liên kết; worktree đã đóng thì mở ra, worktree đang mở thì được chọn
- [ ] Xóa worktree (chỉ với worktree liên kết) ghi tên nhánh và đường dẫn; worktree sạch thì xóa luôn,
      worktree có thay đổi thì hỏi thêm lần nữa và Hủy giữ lại các file; nhánh vẫn được giữ
- [ ] Xóa sau khi một client khác đã đổi worktree thì báo "Worktree này đã đổi; hãy xem lại"
      và không xóa gì
- [ ] Sau khi khởi động lại server Herdr, nhãn nhánh và Xóa worktree vẫn còn
- [ ] Repo chậm (`strace -e inject`, ổ mạng) không làm thanh bên chậm theo

### Tab phiên (máy tính)

- [ ] Khi bật cài đặt này, các tab nằm chung hàng tiêu đề
- [ ] Chuyển phiên thì thanh tab tự cuộn tới tab của phiên đó
- [ ] Bấm tab thì chuyển phiên
- [ ] Tab đang mở được tô sáng

### Dải pane (tab nhiều pane, chỉ Herdr)

- [ ] Tab chỉ có một pane thì dải pane ẩn
- [ ] Tab có nhiều hơn một pane thì dải pane hiện, mỗi pane có một nhãn trạng thái agent
- [ ] Chọn một pane thì terminal chuyển sang pane đó, còn Herdr trên máy tính vẫn giữ nguyên focus
- [ ] Nút X cạnh một pane hỏi "Đóng pane?"; Hủy thì giữ, "Đóng pane" chỉ đóng pane đó
- [ ] Đóng pane đang xem thì terminal chuyển sang một pane khác cùng tab

### Liên kết sâu

- [ ] `<base>/#/s/<group>/<tab>` mở đúng phiên đó sau khi tải
- [ ] ID không tồn tại thì giữ phiên hiện tại và hiện toast
- [ ] Mở một liên kết chỉ chuyển màn hình: không gửi phím, không tạo hay đóng phiên nào
- [ ] Chuyển phiên, tab hoặc pane thì địa chỉ đổi theo, còn lịch sử trình duyệt không dài thêm
- [ ] "Sao chép liên kết" trong menu Tùy chọn khác sao chép liên kết hiện tại

### Thông báo từ agent

Dùng bản build production (service worker tắt trong `pnpm dev`) và một pane đang chạy Claude Code.

- [ ] Cài đặt → Thông báo → "Thông báo khi agent cần bạn": bật lên thì trình duyệt xin quyền;
      bị từ chối thì ghi "Đã bị chặn trong cài đặt trình duyệt" và vẫn tắt
- [ ] Chrome trên máy tính, tab đang ở nền: khi agent xin quyền, có đúng một thông báo "Agent cần bạn"; bấm vào thì
      trình duyệt chuyển tới tab đó, ở đúng pane
- [ ] Agent xong một lượt thì có thông báo "Agent đã xong". Nếu không có push (server cũ hơn) thì pane đang xem
      trong cửa sổ đang dùng không có thông báo; nếu có push thì có một thông báo, thay cho thông báo trước đó của
      pane này
- [ ] Chrome trên Android (ứng dụng đã cài), PWA đang đóng: agent hiện hộp thoại thì có push, chạm vào push thì mở
      đúng pane
- [ ] Tab chưa ai đặt tên, đang chạy Claude Code hoặc Codex: thông báo của trang và push gọi tab theo tiêu đề cuộc trò
      chuyện, giống thanh tab; ẩn workspace của tab thì cả hai chỉ ghi tên gốc của tab (chẳng hạn một con số), không bao
      giờ ghi tiêu đề
- [ ] Chrome và Firefox trên máy tính, đã đóng mọi tab Termote: push vẫn tới
- [ ] Ứng dụng trên Màn hình chính của iPhone/iPad (iOS 16.4+): bật lên thì đăng ký nhận, push tới khi
      ứng dụng đang đóng; trong Safari thì hiện gợi ý thêm vào Màn hình chính
- [ ] Đăng ký bị thu hồi trong trình duyệt: lần push sau nhận 410 và server bỏ đăng ký đó
- [ ] `termote start --fresh`: không thiết bị nào nhận push cho tới khi đăng nhập lại
- [ ] Đăng xuất: thiết bị đó không nhận push nữa
- [ ] Có đăng ký nhưng không mở trang nào, chạy `tmux kill-session -t main`: `main` không được tạo lại
- [ ] `ls -l ~/.local/state/termote/push`: các file 0600 trong thư mục 0700

### Gửi cảnh báo tới dịch vụ khác

Hãy gửi vào một kênh riêng tư, vì tin nhắn có ghi tên máy, workspace, tab và pane.

- [ ] Trong Cài đặt → Thông báo → **Gửi thêm tới**, chọn `ntfy`, Slack, Discord, Telegram hoặc JSON: có lời cảnh báo rằng
      các tên trên sẽ được gửi đi. Lưu lại rồi bấm **Gửi thử** thì nhận được một tin
- [ ] Đóng hết các trang Termote rồi để Claude Code xin quyền: vẫn nhận được tin
      `<máy> · <workspace> › <tab> › claude: xin quyền`, trong tin không nói agent xin quyền làm gì; tab chưa ai đặt tên được gọi bằng tên gốc (chẳng hạn
      một con số), không bao giờ bằng tiêu đề cuộc trò chuyện
- [ ] Đặt "Lượt đã xong" thành Tắt, hoặc tắt một loại cảnh báo về việc, thì không còn nhận tin loại đó; "Lượt đã xong" còn
      có Chỉ lượt dài và Luôn báo
- [ ] Mở Termote qua địa chỉ LAN hoặc Tailscale, bật **Link tới pane** rồi lưu: bấm link trong tin trên thiết bị khác thì
      tới đúng pane. Nếu lưu từ `127.0.0.1` hoặc từ ứng dụng desktop, Cài đặt báo rằng thiết bị khác không mở được link
- [ ] Sau khi lưu, Cài đặt chỉ còn hiện tên host (với Telegram là `…`), không hiện lại URL hay token
- [ ] Nhập sai URL rồi bấm **Gửi thử**: gửi không được, Cài đặt ghi lỗi của lần gửi gần nhất và không để lộ URL
- [ ] Chọn Tắt thì Termote hỏi "Ngừng gửi cảnh báo?" rồi mới xóa nơi nhận. Nơi nhận cũng bị xóa khi đặt mật khẩu mới, hoặc
      khi thu hồi thiết bị đã lưu nó

### Tổng quan agent

Mở từ nút lưới trên thanh bên (máy tính) hoặc mục "Tổng quan agent" trong menu chế độ xem (điện thoại).

- [ ] `#/overview` mở màn hình này đè lên các pane; tải lại vẫn giữ; Esc, nút đóng, Back hoặc
      chọn một phiên thì thoát; Sao chép liên kết sao chép `#/overview`
- [ ] Mỗi pane đang chạy agent có một thẻ, ở mọi group: chờ bạn trước, rồi đang làm, xong, rảnh;
      trong cùng trạng thái, thẻ ở lâu nhất đứng trước; thời gian khớp trên hai thiết bị có đồng hồ lệch nhau
- [ ] Thẻ Claude hiện tin nhắn cuối, nhánh và các file đã đổi, cùng tỉ lệ context, token
      và model, cả trên psmux
- [ ] Claude Code chạy Opus 5.5 không có `--model`: cửa sổ context trên thẻ là 1M, không có `~`; sau
      `/model claude-sonnet-4-6` thì thành 200k, sau `/model claude-sonnet-4-6[1m]` lại là 1M; tỉ lệ
      khớp với status line và `/context`
- [ ] Tỉ lệ trên thẻ Codex khớp với "% context left" của chính Codex (100 trừ số đó, sai lệch trong 1%)
- [ ] Có một pane Codex dùng gói ChatGPT thì dải Tài khoản hiện cửa sổ 5h và 7d, thời điểm mỗi cửa sổ đặt lại và
      "cập nhật N phút trước"; quá 30 phút thì dải mờ đi; dải mất khi không còn pane Codex nào
- [ ] Chip trên thanh tiêu đề hiện `ctx N%` cho pane đang chạy agent (và cửa sổ Codex đầy nhất); trên điện thoại chỉ
      hiện phần đầy hơn, shell thường thì không hiện gì; bấm chip thì mở màn hình tổng quan ở đúng thẻ của pane đó,
      thẻ có viền màu nhấn cho tới khi bạn chuyển sang chỗ khác; tắt Cài đặt →
      "Mức dùng của agent trên thanh tiêu đề" thì chip ẩn
- [ ] tmux/psmux: có ghi chú "Mỗi cửa sổ chỉ theo dõi được pane đang hiện."; Herdr và Zellij: không có
- [ ] Thẻ Claude mở chế độ xem Chat của nó (cả ở group khác); nút terminal của thẻ mở terminal; thẻ
      của agent không có Chat thì mở terminal
- [ ] Bộ lọc đếm agent và không đổi bộ lọc của thanh bên
- [ ] Kính lúp của màn hình tổng quan thu hẹp các thẻ (tab, group, pane, agent, tiến trình) cùng với bộ lọc; Enter
      mở thẻ đầu tiên, Esc xóa ô tìm và vẫn ở màn hình tổng quan; ô tìm không lọc hàng chờ Cần bạn
- [ ] Hai phiên Claude Code cùng xin quyền: "Cần bạn" hiện phiên chờ lâu nhất;
      chạm "Yes" hai lần liền chỉ trả lời phiên đó; "Đã trả lời." chờ bấm Tiếp, rồi hiện phiên còn lại
- [ ] Hộp thoại nhiều bước (nhiều tab): trả lời một tab chưa tính là trả lời; bấm Submit mới tính
- [ ] Bỏ qua thì chuyển tiếp; "Hiện lại" đưa các hộp thoại đã bỏ qua trở lại
- [ ] Chỉ xem: hộp thoại hiện mà không có nút, và nói rõ lý do
- [ ] Zellij: trả lời được hộp thoại của một pane chưa mở stream nào; tab mà terminal đang hiện giữ
      nguyên kích thước
- [ ] Agent đang làm mà im lặng quá Cài đặt → "Agent bị kẹt" (mặc định 10 phút) thì có dòng đồng hồ cát; dòng này
      mất khi agent viết tiếp; subagent của nó còn đang viết thì không hiện
- [ ] Mở màn hình tổng quan không làm chế độ xem Thay đổi chậm hơn trước (20 repo đang mở)
- [ ] Lịch sử trên thẻ: dải của giờ vừa qua khớp với nhật ký Hoạt động của agent đó; sau khi
      dời window tmux của nó (hoặc đổi tên phiên Zellij của nó từ Termote), dải vẫn là của nó
- [ ] Một phiên Claude Code chạy 2-3 subagent nền: Lịch sử liệt kê chúng là `running` cho tới khi từng
      cái kết thúc, rồi `done` trong vòng 3 s; subagent nằm trong subagent khác thì thụt vào dưới nó; khi thu
      lại, nút ghi "2 subagent, 1 đang chạy"
- [ ] Khi bật giảm chuyển động (cài đặt của hệ điều hành), Lịch sử không có hiệu ứng động nào
- [ ] Hoạt động: dòng mới nhất ở trên; chọn một trạng thái trong bộ lọc thì chỉ còn các lần chuyển sang trạng thái
      đó; bấm một dòng thì mở pane của nó, dòng của window đã đóng thì không làm gì; trên màn hình rộng là một cột
      cạnh các thẻ, trên điện thoại là một bảng trượt (360 px, không cuộn ngang)

### Orchestrator

Server native (Linux hoặc macOS), từ hai pane trở lên chạy Claude Code hoặc Codex, một trong số đó là
orchestrator.

- [ ] `termote skills install` cài skill cho Claude Code và Codex; `skills status` hiện skill đó;
      `skills uninstall` gỡ nó. Nếu cài từ marketplace termote-plugins thay vào đó (Claude Code:
      `/plugin marketplace add lamngockhuong/termote-plugins`, `/plugin install termote@termote`;
      Codex: `codex plugin marketplace add ...`, `codex plugin add termote@termote`) thì skill cũng được nạp
- [ ] Sau `termote update` (hoặc `brew upgrade termote && termote restart`) lên phiên bản đi kèm skill khác,
      `skills status` báo skill đã cài khớp với phiên bản đó; skill bạn đã sửa thì được giữ nguyên, và lệnh
      cập nhật nhắc bạn chạy `termote skills install`
- [ ] Gợi ý trên tab Kế hoạch trống, và nút **?** của nó, hiện các dòng lệnh cài đặt, mỗi dòng có nút sao chép riêng
- [ ] Khi được nhờ giao nhiệm vụ cho một agent trong worktree mới, orchestrator chạy `agents start
      --worktree ... --job`: việc đó hiện trong Kế hoạch, thẻ của nó ghi agent, pane và nhánh
- [ ] Trên Windows, `agents start --kind codex` (không kèm lời nhắc), rồi `agents send <pane> -` khi ô
      nhập đã hiện: Codex nhận tin nhắn, sau đó `job set <id> --pane <pane> --state active` chạy được;
      khi Codex còn hiện hộp xem lại hooks thì `send` bị từ chối (`input_not_ready`), không gõ gì vào
- [ ] `job add --priority high --after <job>`: thẻ hiện dấu ưu tiên cao và **Chờ 1 việc**; `jobs --ready` chưa liệt
      kê việc này khi việc kia chưa xong; đặt ngược lại cho việc kia chờ việc này thì bị từ chối (`job_cycle`)
- [ ] Rê chuột lên chip **Chờ 1 việc** của việc đang chờ thì thấy tên việc đầu; thẻ của việc đầu hiện
      **1 việc đang chờ việc này** kèm tên việc đang chờ
- [ ] **Đồ thị** phía trên Kế hoạch vẽ hai việc thành một chuỗi từ trái sang phải, có đường nối; việc không liên
      quan tới việc nào khác thì chỉ tính vào số đếm bên dưới, cạnh link **Cột** để quay lại. Chạm một nút thì mở
      chi tiết của việc đó; tải lại trang thì Kế hoạch vẫn ở **Đồ thị**
- [ ] Ở độ rộng 390px, đồ thị là một dàn ý thụt lề; việc chờ hai việc chỉ hiện một lần, lần sau là
      _xem ở trên_; trang cuộn bình thường khi lướt qua nó
- [ ] Việc thuộc một workspace đang ẩn nằm trong chuỗi thì chỉ hiện **Đã ẩn**, không lộ tiêu đề
- [ ] Trong một repo đã đăng nhập `gh`, **Thêm việc**, chọn workspace, **Từ issue**: danh sách các issue
      đang mở hiện ra; chọn một issue do người ngoài viết thì tiêu đề điền là `Issue owner/repo#n`, issue do
      thành viên viết thì điền tiêu đề của issue; chi tiết của việc có link tới issue
- [ ] `job add --issue <n> --workspace <id>`, rồi `agents start --workspace <id> --kind claude --job <id>`: tin nhắn
      đầu tiên agent nhận được là câu nói về issue (`gh issue view`, `Closes owner/repo#n`); khi pull request của nó
      có `Closes`, phần chi tiết của việc ghi rằng nó sẽ đóng issue đó
- [ ] Agent của một việc đang ở hộp thoại xin quyền: việc đó chuyển sang **Đang chờ bạn**
- [ ] **Sao chép mã** trong chi tiết của việc sao chép id của nó
- [ ] `ask add --text 'Merge now?' --choice Yes --choice Later --job <id>` in ra `Q1`: nút tổng quan
      hiện số câu hỏi (một chấm trên menu chế độ xem của điện thoại), mục "Chờ bạn" của Kế hoạch và danh sách
      chat của orchestrator liệt kê câu hỏi đó
- [ ] Trả lời bằng cách chọn một lựa chọn: ô nhập của orchestrator nhận dòng
      `Q1 answered in the PWA (choice 1): ...`. Nếu ô đó đang có bản nháp, câu trả lời được giữ lại và ghi là đang
      chờ gõ; khi bản nháp không còn và agent đã rảnh thì mới gõ vào
- [ ] Bấm **Bỏ qua** thì dòng `Q1 dismissed in the PWA: ...` cũng được gõ vào theo cách đó; `agents wait --mine` báo
      điều này một lần
- [ ] Chạy `ask add --job <id> --review <file>` cho một việc có worktree: thẻ liệt kê các file, bấm vào thì mở ở chế
      độ chỉ đọc. Bấm **Yêu cầu sửa** kèm ghi chú thì dòng
      `Q1 was answered in the PWA; run termote agents ask close Q1` được gõ vào, và chạy lệnh đó thì in ra
      `changes requested: <ghi chú>`. Nếu có file bị sửa trước khi bạn trả lời, thẻ ghi rõ file nào đã đổi và hiện
      lại file đó. Việc chưa bắt đầu mà còn câu hỏi chưa trả lời thì hiện **Chờ bạn**, và `start --job` không khởi
      động nó
- [ ] Thiết bị chỉ xem thấy có bao nhiêu câu hỏi đang chờ và id của chúng, không thấy nội dung
- [ ] Mở một máy khác từ mục Máy thì tab Kế hoạch là của máy đó; trả lời và bỏ qua câu hỏi của máy đó ngay tại đây
- [ ] Khi nhánh của một việc đã có pull request, thẻ của việc hiện chip pull request; `job ci <id> --refresh` đọc
      lại. Nếu có check thất bại, gửi nó từ phần chi tiết thì ô nhập của agent nhận được
- [ ] Có review yêu cầu sửa trên commit mới nhất của pull request đó: chi tiết của việc hiện review kèm tên người
      review, và có một push. Bấm **Gửi review mới cho agent** thì chỉ số PR và các lệnh `gh` được dán vào, không
      kèm nội dung hay tên người review
- [ ] `job finish <id> --close --remove-worktree` bị từ chối khi worktree còn thay đổi chưa commit
      hoặc commit chưa push; push xong thì lệnh đóng tab, xóa worktree và việc chuyển sang xong
- [ ] Tạo worktree bằng `git worktree add` và để một file chưa commit trong đó: `agents start --worktree <nhánh đó>
      --base main` báo ra stderr rằng `--base` không được dùng rồi vẫn mở agent ở đó; `job finish <id> --close
      --remove-worktree` bị từ chối, còn `job finish <id> --close` đóng tab cùng workspace, và thư mục, file cùng
      nhánh vẫn còn nguyên
- [ ] **Kết thúc và dọn** trong chi tiết của một việc mà tab của agent chưa ai đặt tên: hộp thoại gọi tab theo tiêu đề cuộc
      trò chuyện, giống thanh tab, kể cả khi đang mở một máy khác trong mục Máy
- [ ] Một việc đang chờ xem lại dùng worktree do việc khác tạo (việc kia đã kết thúc hay chưa đều phải thử): bấm
      **Kết thúc và dọn** trong chi tiết của nó thì hộp thoại nêu worktree được giữ lại và tab đóng, còn thư mục, các
      file chưa commit và nhánh vẫn nguyên vẹn
- [ ] Workspace của worktree có tab thứ hai, một shell đang ở dấu nhắc: `job finish` bị từ chối, ghi
      tên tab đó và khóa của nó; chạy lại với `--close-tabs <key>` thì đóng cả hai tab và xóa worktree.
      Thay cho `--close-tabs`, **Xem các tab** trong chi tiết của việc xác nhận đúng các tab đó. Khi tab đó
      đang chạy `sleep 600` thì lệnh bị từ chối và không đóng gì
- [ ] Hai worker Claude Code trong hai worktree của một repository chỉ dùng để thử, khởi động bằng prompt cho phép một
      worker nhắn cho worker kia: câu hỏi gửi bằng công cụ `SendMessage` được trả lời; tin nhờ xóa một file thì bị từ
      chối và được báo cho bạn; giữa bypass và auto thì tin bị giữ lại, và chỉ bạn mới duyệt được
- [ ] `jobs prune --dry-run` chỉ liệt kê các việc đã xong, và không xóa gì
- [ ] herdr-core (`--mux hc`, Linux hoặc macOS): `agents list --json` của một agent ghi đúng pane của
      chính nó vào `self`, và `job finish` chạy từ pane đó không bị từ chối vì không rõ pane
- [ ] `job export <id> --out jobs.json` chỉ xuất được việc chưa làm; file tạo ra có quyền 0600, và nếu file đã có sẵn thì
      lệnh từ chối ghi đè. Mang file sang máy tính khác, chạy `job import jobs.json --workspace <id> --dry-run` để xem trước
      các prompt mà chưa thêm gì; bỏ `--dry-run` thì các việc vào Kế hoạch ở đó, nhập lại lần nữa cũng không bị trùng

### Tự động, lịch và trigger pull request

Cần server native, một git repository đang mở làm workspace, và một trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã
ghép có toàn quyền.

- [ ] Cài đặt → Tự động lúc đầu tắt, nên việc đã duyệt vẫn nằm yên ở Chưa làm
- [ ] Thêm việc bằng `job add` với `--kind claude --worktree <branch>`: trong chi tiết của việc, mục **Tự chạy** ghi agent,
      chế độ, worktree, đoạn đầu của prompt và có nút **Duyệt**; `jobs --auto` cũng liệt kê việc vừa thêm
- [ ] Bấm Duyệt rồi bật Tự động: trong vòng một phút, Termote tạo worktree, mở một tab mới mà không chuyển bạn sang đó, khởi
      động agent rồi gửi prompt. Nếu còn một việc nữa đã duyệt thì ít nhất một phút sau mới tới lượt
- [ ] Sửa prompt của một việc đã duyệt: Termote ghi "Đã thay đổi sau khi bạn duyệt. Hãy duyệt lại" và không khởi động việc
- [ ] Với chế độ nới quyền của agent, Termote cảnh báo rằng worktree không ngăn được agent ghi ra bên ngoài
- [ ] Đặt "CPU dưới %" thấp hơn mức CPU đang dùng: Cài đặt ghi `Đang chờ: CPU đang ở …%` và không việc nào khởi động
- [ ] Agent vừa khởi động đã hỏi có tin cậy thư mục không: Termote chờ bạn trả lời. Nếu bạn đóng hộp thoại đó, việc dừng lại
      cho tới khi bạn bấm **Thử lại**
- [ ] Sau ba lần liên tiếp khởi động không thành công, Termote thôi không thử nữa, gửi push báo cho bạn và hiện nút **Thử lại**
- [ ] Mục Tự chạy có phần "Ghi chú của Termote cho agent", mặc định thu gọn và không sửa được. Khi cần hỏi, agent dùng
      `termote agents ask add` chứ không hỏi trên màn hình của nó
- [ ] Chạy `termote agents automation off` thì Tự động tắt, agent nào đang chạy vẫn chạy tiếp; không có lệnh nào để bật lại
- [ ] Duyệt một việc không tạo worktree, rồi `cd` một pane trong workspace của nó sang thư mục khác: thẻ của việc hiện
      "Chưa khởi động được" kèm lý do và cách xử lý, `termote agents job show <id>` cũng vậy. Thử tiếp khi mọi pane đều ở
      thư mục khác, và khi workspace đã đóng. Đưa mọi thứ về như cũ thì thẻ không còn báo nữa và việc khởi động
- [ ] Khi khởi động không thành (lệnh của agent không có trong PATH), thẻ của việc hiện "Khởi động thất bại" kèm lý do
- [ ] Khi server chạy trong container, Cài đặt → Tự động ghi rằng chỉ server chạy native mới tự khởi động việc
- [ ] Trong Kế hoạch → **Lịch**, bấm Lịch mới và nhập `*/5 * * * *`: năm lượt kế tiếp hiện ra theo múi giờ đã chọn; nhập sai
      thì có lời giải thích sai ở đâu. Bấm **Lưu và duyệt**, tới giờ thì Kế hoạch có thêm một việc với ngày giờ trong tiêu đề
- [ ] Tới giờ mà việc của lượt trước vẫn ở Chưa làm hoặc Đang làm thì lượt này bị bỏ qua; lần bỏ qua đầu tiên có push báo
- [ ] Tắt server lúc tới giờ chạy và để quá 2 phút mới bật lại: Termote không tự thêm việc nào, chỉ báo trong Kế hoạch là có lượt bị
      lỡ. Bấm **Chạy bù** thì có thêm một việc, bấm **Bỏ qua** thì không
- [ ] Lịch do agent đề xuất bằng `termote agents schedule propose <json>` nằm chờ trong Kế hoạch, bạn lưu thì mới bắt đầu chạy
- [ ] Trong **Trigger pull request** (cần đăng nhập `gh` trước), bấm Thêm trigger rồi nhập tác giả và nhánh gốc: phần xem
      trước điền sẵn giá trị cho `{pr}`, `{head7}` và các biến khác. Dùng một biến không có thì không lưu được; danh sách chế độ
      không có Bỏ qua mọi quyền
- [ ] Khi một tác giả trong danh sách mở pull request mới vào nhánh gốc đó, Kế hoạch có thêm việc `<tiêu đề> · PR #<n>` với
      nhánh worktree kết thúc bằng `-pr<n>-r1-…`. Pull request của người khác, vào nhánh khác, hay còn là bản nháp thì không có việc
- [ ] Đợi lượt đầu xong rồi đẩy thêm commit lên pull request đó: sau số phút chờ đã đặt mà không có commit nào nữa, Kế hoạch có
      thêm việc cho lượt 2. Trên pull request không có bình luận nào do Termote đăng
- [ ] Vẫn trigger đó, điền thêm **người review**: form hiện tài khoản của người đó rồi mới cho lưu. Pull request không nhờ ai
      review, hoặc chỉ nhờ một team có người đó, thì không có việc; khi được nhờ trực tiếp thì lần đọc sau có việc. Người đó
      gửi review xong, commit mới vẫn có lượt tiếp theo
- [ ] Trigger có người review trên một máy chạy bản Termote cũ hơn: cả form lẫn `trigger propose --machine` đều nhắc cập nhật
      máy đó, và không lưu gì ở đó
- [ ] Đề xuất gửi bằng `termote agents trigger propose <json>` nằm ở mục **Trigger nháp**, có ghi pane đã gửi, và chưa chạy gì.
      Lệnh báo lỗi ngay khi prompt có biến lạ, nhánh gốc không có trên GitHub, hoặc đã có 10 trigger nháp đang chờ
- [ ] Bấm **Xem** ở một trigger nháp: form điền sẵn, hiện tài khoản GitHub của từng login rồi mới cho lưu. Nút **Xem pull
      request khớp** liệt kê các pull request đang mở mà không thêm việc nào. Lưu xong thì bản nháp thành trigger

### Máy khác qua SSH

Cần một Termote khác, đã thêm bằng `termote machine add <alias>`.

- [ ] Từ thanh bên, mở máy kia rồi quay về máy này: trang cũ mờ dần sang trang mới, không có lúc nào trắng màn hình, và danh
      sách máy có sẵn ngay từ đầu. Nếu hệ điều hành đặt giảm chuyển động thì trang đổi ngay, không có hiệu ứng
- [ ] Tắt Termote trên máy kia: thanh bên hiện nút **Thử lại** dưới tên máy. Bật lên rồi bấm nút đó thì thấy "Đang thử lại…",
      sau đó máy trực tuyến ngay. Thiết bị chỉ xem không có nút này
- [ ] Để máy kia ngoại tuyến một lúc lâu: `termote logs` ghi `machine <label>: still …` kèm lỗi của ssh, mỗi 10 phút nhiều nhất
      một dòng
- [ ] `termote machine ssh-hosts` liệt kê những `Host` trong `~/.ssh/config` mà bạn chưa thêm, không kể các mẫu như `*.lan`
- [ ] Khi đang mở máy kia, Cài đặt → Tự động ghi rõ tên máy và hỏi lại trước khi bật; duyệt một việc của máy đó thì agent chạy
      trên chính máy đó
- [ ] Kế hoạch của máy kia có đủ lịch, đề xuất, lượt bị lỡ và trigger của nó. Khi tạo hay sửa, form ghi rõ tên máy; lưu xong,
      chạy `termote agents schedule list` trên máy đó thì thấy lịch vừa tạo
- [ ] Đề xuất gửi bằng `termote agents --machine <m> schedule propose --workspace <id> <json>` nằm trong Kế hoạch của máy kia và
      có ghi "Đề xuất từ một Termote khác"; gửi bằng `trigger propose` thì nằm ở mục **Trigger nháp trên <máy>**
- [ ] Khi agent trên máy kia nhờ xem lại file, bạn mở được file ngay trong thẻ câu hỏi; khi agent đề xuất thiết lập worktree,
      thanh thông báo ghi rõ tên máy
- [ ] Khi đang mở máy kia, Cài đặt → Giới thiệu cho biết máy đó dùng backend terminal nào và cập nhật được backend đó trong một
      tab mở trên máy đó
- [ ] Nếu máy kia chạy bản Termote cũ hơn, Termote nhắc cập nhật máy đó và không hiện nút **Duyệt**

### Số liệu server

- [ ] Trên mọi màn hình, thanh tiêu đề có chip Server gồm một icon và một giá trị: CPU hoặc RAM, bên nào cao hơn thì
      hiện, hoặc pin nếu pin đang đáng lo nhất. Rê chuột lên thì thấy mọi giá trị
      (`Server: CPU 23%, RAM 61%, pin 84%`). Các tab phiên vẫn đủ chỗ
- [ ] Điện thoại: các chip Server, mức dùng của agent và giới hạn gói gộp thành một nút đồng hồ đo, chấm
      của nó có màu theo chip đầy nhất; chạm vào thì hiện một popover nằm gọn trong màn hình, có dòng Server
      (mở bảng Server), dòng Pane này (mở màn hình tổng quan ở thẻ của pane) và giới hạn gói; menu ⋯ vẫn đầy đủ
- [ ] Chạm vào chip: bảng Server hiện phạm vi ("Máy này"), đường CPU và bộ nhớ lấp dần từ phải
      sang trong 15 phút, load 1/5/15, và các thanh đo bộ nhớ, swap (khi có),
      ổ đĩa và pin
- [ ] macOS: các số lệch Activity Monitor trong vài %, bộ nhớ đánh dấu xấp xỉ (`~`), pin
      khớp với thanh menu (đang sạc, thời gian còn lại)
- [ ] Linux: bộ nhớ và swap khớp với `free -b`, ổ đĩa với `df ~`, load với `/proc/loadavg`
- [ ] Windows: CPU và bộ nhớ khớp với Task Manager, không có chỉ số `load`, laptop thì có pin
- [ ] WSL: phạm vi "Máy ảo WSL", có thanh đo "Ổ Linux (ảo)" và "Ổ C: của Windows"; pin
      hiện khi `ls /sys/class/power_supply` liệt kê một pin, nếu không thì không có thanh đo pin
- [ ] Chế độ container: phạm vi "Container" kèm ghi chú, không có pin; khi container bị giới hạn bộ nhớ
      2 GB (`podman update --memory 2g <name>`, hoặc `docker update`), bộ nhớ ghi "Bộ nhớ · giới hạn của container" là 2 GB và
      `termote status` hiện `RAM n% (x/2 GB limit)`
- [ ] CPU trên 80% hoặc bộ nhớ trên 80% thì chip chuyển màu hổ phách, 95% thì đỏ; pin từ 20% trở xuống
      khi đang xả thì chuyển hổ phách, 10% thì đỏ
- [ ] Tắt Cài đặt > Thanh bên & tab > **Số liệu server trên thanh tiêu đề**: chip biến mất và trình duyệt không gửi
      request `/api/mux/system` nào nữa
- [ ] Thiết bị chỉ xem thấy chip và bảng
- [ ] `termote status` in một dòng `Host:`; `termote status --json` có object `system`

### Toàn màn hình (máy tính)

- [ ] Nút toàn màn hình hiện trên thanh tiêu đề (chỉ trên máy tính)
- [ ] Bấm thì bật/tắt chế độ toàn màn hình
- [ ] Icon đổi giữa Maximize/Minimize
- [ ] Esc/F11 thoát toàn màn hình và trạng thái nút cập nhật theo
- [ ] Nút ẩn ở nơi không dùng được toàn màn hình (iPhone xoay ngang, hoặc `document.fullscreenEnabled` là false)

### Thao tác với phiên (điện thoại)

- [ ] Nút Sửa/Xóa ẩn theo mặc định
- [ ] Vuốt trái/phải trên một phiên thì hiện nút Sửa/Xóa
- [ ] iPad (thanh bên kiểu máy tính, cảm ứng): vuốt trái/phải trên một dòng của thanh bên thì hiện Xóa/Sửa; chạm vào
      một dòng đang mở chỉ đóng nó lại; bấm bằng bàn di chuột vẫn chọn; nhấn giữ rồi kéo vẫn sắp xếp lại được
- [ ] Có `caps.reorderTabs`: Dời lên/Dời xuống trong menu ⋯ của "Phiên đang mở"
- [ ] Điện thoại: dòng "Phiên đang mở" và bộ lọc agent vẫn ghim dưới tiêu đề khi danh sách
      cuộn

### Phiên qua API

- [ ] Liệt kê phiên qua API: `curl 127.0.0.1:7680/api/mux/snapshot`
- [ ] Chuyển phiên qua API được
- [ ] `POST /api/mux/tabs/<id>/move {"index":0}` trả `{ok, id}` (id mới trên tmux);
      `{"index":99}` → 400 `invalid_index`; dời group trên tmux → 501 `unsupported`
- [ ] `DELETE /api/mux/tabs/<id>?key=<another window's @N>` → 409 `changed`, không đóng gì
- [ ] Trạng thái phiên vẫn giữ qua các lần terminal kết nối lại

---

### herdr-core (hc)

Linux hoặc macOS, `termote start --mux hc` với hc 0.1.23, ứng dụng herdr đang đóng.

- [ ] Phần lõi chưa từng chạy ứng dụng herdr: Tạo workspace lấy đúng tên đã nhập; Chia sang phải, rồi
      Chia xuống dưới trên pane mới: ba pane, pane thứ ba nằm dưới pane thứ hai, trong chế độ xem bố cục
- [ ] Phóng to, Đổi chỗ với pane kế tiếp, Đổi kích thước sang trái và Đổi tên pane đều chạy, vẫn còn sau
      khi tải lại trang và sau `hc server restart` (bố cục trở lại y như cũ); `hc doc get herdr-app` vẫn trống
- [ ] Mở ứng dụng herdr trên phần lõi đó: Termote vẫn giữ bố cục riêng. Cài đặt → Terminal → **Nguồn bố
      cục** → herdr-app: không cần tải lại, Termote theo bố cục của ứng dụng, menu Pane chỉ còn Chia sang
      phải, Chia xuống dưới và Đóng pane, đổi tên group thì ứng dụng cũng hiện tên mới; chọn lại Termote:
      bố cục cũ trở lại, không bị dựng lại
- [ ] Phần lõi từng chạy ứng dụng herdr và còn sót bố cục của nó (`hc doc get herdr-app` không trống),
      `hc doc get termote-layout` trống (giống máy trong báo cáo lỗi): Termote lấy tên, thứ tự và cách chia pane của
      ứng dụng làm điểm xuất phát; tab mới có tên ngay, đổi tên, di chuyển và chia pane được; `hc doc get herdr-app`
      không đổi
- [ ] `--no-auth --allow-hc-no-auth`: mục Nguồn bố cục vẫn hiện nhưng mờ đi, kèm dòng nói chỉ đổi được từ
      trình duyệt đã đăng nhập hoặc thiết bị đã ghép cặp; thiết bị chỉ xem không thấy mục này
- [ ] Với bản ứng dụng herdr mới nhất, chế độ herdr-app: (a) tắt ứng dụng, tạo tab mới có tên từ PWA, đợi 15 giây
      rồi mở ứng dụng: tab nằm đúng workspace, đúng tên, không có pane trùng; (b) ứng dụng đang mở, tạo tab mới từ
      PWA đồng thời kéo đổi chỗ một tab trong ứng dụng quanh giây thứ 15: thao tác của ứng dụng không mất, không
      hiện "Layout changed elsewhere"; (c) đổi tên và sắp xếp từ cả hai phía đều hiện ở cả hai bên
- [ ] Trong một pane, `hc run --bg -- sleep 300`: có tab ngay sau tab của pane đó; từ shell khác,
      `hc run --bg --no-parent`: nằm trong **Terminal khác**; cả hai đổi tên và đóng được, nhưng không chia pane
      được
- [ ] Agent bị chặn (`bash -c "printf '\033]7501;state=blocked:app=codex:kind=permission:progress=60:msg=QWxsb3c=\033\\\\'; sleep 60"`):
      màn hình tổng quan hiện "Cần cấp quyền", lý do trích "Allow" và 60%; thiết bị chỉ xem chỉ thấy
      trạng thái
- [ ] Hai máy tính cùng mở một tab trong bố cục riêng của Termote: máy gõ hoặc bấm sau cùng quyết định
      khổ pane
- [ ] Cài đặt → Terminal → **Khôi phục màn hình khi mất terminal**: hiện đường dẫn config.toml; chỉ mở Cài đặt thì
      file chưa đổi; bật lên thì ghi `restore_screen = true`, tắt thì ghi `false`; config.toml hỏng thì công tắc mờ
      đi và file giữ nguyên

## Chế độ xem Chat (Claude Code, Codex)

Chạy trên tmux (Linux/macOS), psmux (Windows) và Herdr (đã chạy `herdr integration install claude`).

### Khi nào có Chat

- [ ] Tab đang chạy `claude` có nút chuyển Terminal/Chat; tab không chạy thì không có
- [ ] Thoát Claude Code thì nút chuyển ẩn đi và quay về terminal
- [ ] Điện thoại: thanh tiêu đề hiện một nút chế độ xem (icon của chế độ xem hiện tại) thay cho các tab; nút này mở
      menu các chế độ xem, chế độ xem hiện tại có dấu tích, và tên phiên vẫn giữ đủ chỗ
- [ ] Window tmux chia đôi: chat đi theo pane đang focus; đổi focus giữa chừng thì tin nhắn cũng không lọt vào pane
      shell

### Lịch sử cuộc trò chuyện

- [ ] Hiện toàn bộ cuộc trò chuyện: tin nhắn của người dùng (kèm ghi chú nếu có ảnh đính kèm), câu
      trả lời dạng markdown, lệnh gọi tool thu gọn kèm kết quả
- [ ] Lượt mới hiện trong vòng 2 giây; cuộn lên thì vẫn giữ vị trí khi có mục mới tới
- [ ] Ảnh trong câu trả lời hiện thành link chữ và không tải gì (bảng network của trình duyệt không có
      request nào tới origin khác)
- [ ] `/clear` hoặc `/resume` trong terminal: chat chuyển sang transcript mới trong vòng 2 giây,
      không trộn lẫn hai bản
- [ ] Claude Code chạy 2-3 subagent nền: một dải phía trên ô soạn tin ghi
      `3 subagent đang chạy` và liệt kê từng cái với loại, mô tả, tool cuối, thời gian (đếm lên
      mỗi giây) và `↓ 30k tokens` gần với số trong terminal; chạm một lần thì dải thu lại, và
      dải biến mất khi subagent cuối cùng kết thúc
- [ ] Dừng các subagent đó bằng ctrl+x ctrl+k (hai lần) trong Claude Code: trong vòng 3 s dải biến mất, Lịch sử đánh
      dấu từng cái là `stopped` và thẻ không còn báo bận vì chúng
- [ ] Giữa các lần gọi tool, Claude Code có những câu báo tiến độ (trong terminal ghi `· summary`): Chat hiện chúng thành tin
      nhắn riêng, không giấu trong nhóm các bước
- [ ] Bật Cài đặt → Chat → **Hiện câu trả lời đang viết** (lúc đầu tắt): trong lúc Claude Code viết, Chat có khung nét đứt
      `✦ Claude Code đang viết…` với nội dung giống terminal, kể cả khi câu trả lời dài hơn pane hoặc còn tin nhắn đang chờ. Viết
      xong thì khung mất đi, câu trả lời nằm trong cuộc trò chuyện
- [ ] Đổi Cài đặt → Chat → **Bố cục Chat** sang Thẻ hoặc Bong bóng: giao diện đổi ngay, độ rộng chat không đổi, riêng Bong bóng
      có tiêu đề cho từng bước. Chọn lại Cổ điển thì trông như lúc đầu

### Gửi tin nhắn

- [ ] Tin nhắn nhiều dòng (có chữ tiếng Việt) tới Claude Code nguyên văn, thành một lượt
- [ ] Khi Claude Code đang làm, tin nhắn được xếp hàng (một bong bóng `Đang chờ` viền đứt ở cuối
      chế độ xem Chat, "Press up to edit queued messages" trong terminal) và Claude Code đọc nó khi
      sẵn sàng; bong bóng biến mất khi tin nhắn hiện trong cuộc trò chuyện. Tin nhắn xếp hàng
      từ terminal hoặc `termote agents send` cũng hiện thành bong bóng
- [ ] Đang có hộp thoại mở, hoặc ô nhập đang có bản nháp: tin nhắn không gửi được, có báo `input not ready`, và pane
      không nhận phím nào
- [ ] Tin nhắn gõ trước khi một client khác chạy `/clear` thì bị từ chối, và ô soạn tin báo
      cuộc trò chuyện đã đổi
- [ ] `/` ở đầu tin nhắn liệt kê các lệnh (`/exit` đầu tiên, rồi lệnh có sẵn, lệnh và skill của
      project và của người dùng kèm nhãn); gõ thêm thì lọc; chạm, Enter
      hoặc Tab điền `/name` mà không gửi; phím mũi tên di chuyển, Escape hoặc dấu cách đóng danh sách, và
      gõ thêm tên thì danh sách mở lại
- [ ] Gõ `/name` và dấu cách, với một skill có `argument-hint` dài hơn chiều ngang điện thoại: gợi ý tham số hiện bằng
      chữ xám sau tên, xuống nhiều dòng trên điện thoại; bắt đầu gõ tham số thì gợi ý biến mất, và gợi ý không được gửi đi
- [ ] `/` ở đầu một từ phía sau (`ship it /rev`) chỉ liệt kê lệnh và skill tự tạo;
      chọn một mục thì thay đúng từ đó; `see /usr/bin` không mở danh sách nào
- [ ] Trên điện thoại, danh sách nằm phía trên bàn phím và cuộn được; dòng nào cũng dễ chạm
- [ ] `/model` (đánh dấu "sẽ mở trong Terminal") được gửi và terminal hiện bộ chọn của nó
- [ ] `/exit` hỏi trước; Hủy thì không gửi gì, Thoát thì kết thúc Claude Code và ứng dụng quay về
      terminal
- [ ] (Khi đã có vai trò chỉ xem, #236) thiết bị chỉ xem không có ô soạn tin và nút trả lời; chưa có vai trò đó thì
      chỉ unit test kiểm mục này

### Hộp thoại

- [ ] Hộp thoại xin quyền hiện thành một thẻ; mỗi nút chọn đúng lựa chọn đó, Hủy gửi Escape
- [ ] `AskUserQuestion` một lựa chọn (≤ 9 lựa chọn) hiện các nút chọn đúng lựa chọn; `Type something` thành nút
      "Khác…"
- [ ] `Chat about this` có nút riêng, bấm vào thì đưa Claude Code về ô nhập
- [ ] Hộp thoại nhiều bước gồm các câu hỏi một lựa chọn trả lời được tới cuối, mỗi tab một thẻ: hàng
      bước đánh dấu tab đang mở và các tab đã trả lời, và "Submit answers" ở tab Submit gửi đi
- [ ] Chuyển sang tab khác trong terminal (hoặc trả lời trên thiết bị khác) trước khi chạm thì
      không gửi gì; thẻ hiện tab đang mở lúc đó
- [ ] Chạm một bước khác thì mở tab đó (kể cả lùi lại, và nhảy thẳng tới Submit); nếu giữa chừng terminal hiện màn
      hình khác thì dừng lại, và thẻ hiện màn hình đó
- [ ] Câu hỏi hoặc tab multiSelect hiện các nút bật/tắt: mỗi lần chạm tích hoặc bỏ tích một lựa chọn, "Next"
      chuyển tiếp, giữ các lựa chọn và đánh dấu tab đã trả lời
- [ ] "Khác…" mở một ô nhập: câu trả lời tiếng Việt gửi từ đó tới Claude Code thành câu trả lời
      (câu hỏi đơn), hoặc đưa hộp thoại nhiều bước sang tab tiếp theo; Hủy đóng ô nhập, hộp thoại vẫn còn
- [ ] Trên tab multiSelect, "Khác…" thêm chữ đã nhập thành một lựa chọn đã tích, bỏ tích được bằng nút của nó;
      rồi "Next" chuyển tiếp kèm lựa chọn đó
- [ ] Khi con trỏ trong terminal đang ở `Type something` (hoặc đã gõ chữ vào đó và con trỏ vẫn ở đó) thì thẻ chỉ
      đọc; chữ gõ vào đó rồi bỏ đi thì không có nút "Khác…"
- [ ] Di chuyển con trỏ trong terminal giữa lúc mở "Khác…" và lúc Gửi thì không gửi gì
      hoặc dừng trước khi gõ; thẻ hiện hộp thoại đang có trên màn hình
- [ ] Chuyển bước để bỏ qua một tab multiSelect thì tab đó vẫn tính là chưa trả lời (Submit cảnh báo)
- [ ] Câu hỏi có lựa chọn kèm bản xem trước hiện mỗi lựa chọn một nút (nhãn không có chữ xem trước, không có nút
      `Chat about this`); chạm thì chọn lựa chọn đó
- [ ] Trên điện thoại, thẻ hộp thoại cao vẫn đứng yên (pane không co lại bên dưới chế độ xem Chat)
- [ ] Hai thiết bị cùng trả lời một hộp thoại: chỉ một câu trả lời tới được pane
- [ ] "Mở terminal" chuyển sang terminal; stream vẫn kết nối (không kết nối lại)
- [ ] Khi Claude Code đang rảnh mà hiện một menu đè lên ô nhập (ví dụ `Teach auto mode about your environment?`), Chat hiện menu đó
      thành thẻ và agent chuyển sang trạng thái chờ bạn. Lúc này `termote agents send` từ chối và cho biết menu nào đang mở; CLI
      cũng không cho chọn `Don't show again`
- [ ] Tin mà Claude Code giữ lại từ phiên khác (hai phiên ở hai chế độ quyền khác nhau, một phiên nhắn cho phiên kia) hiện
      thành thẻ gồm phiên gửi, nội dung tin và hai nút, cả khi pane rộng lẫn khi pane hẹp; agent hiện là đang chờ và có cảnh
      báo gửi đi. Nút từ chối và nút chuyển tin đều làm đúng như nhãn ghi. `termote agents answer` không in ra chữ nào của
      tin và không cho chọn lựa chọn 2
- [ ] Cùng một tin bị giữ lại hai lần: sau khi từ chối (và sau khi chuyển) ở thẻ đầu, thẻ báo một hộp thoại giống hệt đang
      hiện, khoảng 3 giây sau các nút có lại, và tin thứ hai vẫn còn đó để trả lời

### Chạy lệnh từ Chat

Bật Cài đặt → Chat → **Chạy lệnh từ Chat** (lúc đầu tắt) và mở một pane chỉ có shell, chưa chạy gì.

- [ ] Khi chưa bật, danh sách agent ở ô soạn tin không có **Terminal**
- [ ] tmux: chọn Terminal rồi gửi `ls`. Nếu gặp dấu nhắc lạ, Chat hỏi "Dòng lệnh này có trống không?" trước khi gõ; sau đó lệnh và
      kết quả hiện trong Chat
- [ ] tmux: chạy `read -p 'name? ' n` rồi nhập câu trả lời vào ô bên dưới lệnh; chạy `sleep 600` rồi bấm **Ctrl+C** để dừng
- [ ] Herdr và hc: gửi một lệnh, Chat hiện 200 dòng cuối của pane, liên tục cập nhật và rộng đúng bằng độ rộng chat đã đặt; nút
      Sao chép và Xóa dùng được
- [ ] Herdr và hc: khi `sudo` đang hỏi mật khẩu, Chat không gõ gì vào pane; lệnh nhiều dòng cũng không gửi được
- [ ] Zellij và psmux: danh sách không có Terminal

### Điện thoại (PWA trên Safari iPhone, Chrome Android)

- [ ] Bàn phím ảo không che ô soạn tin
- [ ] Cuộc trò chuyện cuộn mượt; các nút dễ bấm
- [ ] Safari trên iPhone cầm ngang: bàn phím cao hơn cả trang, nhưng khi gõ trong ô soạn tin hay trong terminal, chỗ đang gõ vẫn
      nằm trên bàn phím và ứng dụng không co lại hay giật. Kiểm cả lúc vừa xoay máy (các thanh của Safari đang thu gọn) lẫn khi
      các thanh đó đã hiện lại
- [ ] Trên màn hình rộng 390 px và 320 px, bằng cả tiếng Việt lẫn tiếng Anh: nút gửi của ô soạn tin khởi động không tràn ra ngoài
      khung; thiếu chỗ thì tên agent và tên chế độ được rút ngắn bằng dấu ba chấm

### Codex

Chạy trên tmux (Linux/macOS), psmux (Windows) và Herdr (đã chạy `herdr integration install codex`).
Trên psmux, tin nhắn Chat chạy được; tin nhắn dài có thể mất vài giây mới hiện (nội dung dán được gõ từng đoạn).

- [ ] Tab chạy `codex --no-daemon` có nút chuyển Terminal/Chat; `codex` thường (dùng chung
      daemon) thì không
- [ ] Tin nhắn của người dùng và của Codex, lệnh và thay đổi file đều hiện; lượt mới hiện trong vòng 2 giây
- [ ] Tin nhắn có chữ tiếng Việt tới Codex thành một lượt; tin nhắn trên 1000 ký tự cũng vậy
      (Codex hiện `[Pasted Content N chars]` trước khi Enter)
- [ ] Khi Codex đang làm, tin nhắn được xếp hàng bằng Tab (`Queued follow-up inputs` dưới lượt đó, một bong bóng
      `Đang chờ` viền đứt trong chế độ xem Chat) và chạy sau lượt đó; khi ô soạn tin của Codex đang có bản nháp, tin
      nhắn không gửi được (`Chưa gửi: ...`) và pane không nhận phím nào
- [ ] `/` ở đầu tin nhắn liệt kê lệnh có sẵn của Codex (`/exit` đầu tiên, không có skill);
      `/model` được đánh dấu `sẽ mở trong Terminal` và chuyển sang terminal; `/exit` và `/logout`
      hỏi trước
- [ ] `$` ở đầu một từ, ở đầu tin nhắn hoặc sau chữ khác, liệt kê các
      skill trong `.codex/skills` (`project`), `~/.codex/skills` và `~/.agents/skills` (`user`)
      và các skill đi kèm Codex (`system`); chọn một mục thì chỉ thay đúng từ đó bằng `$name`
- [ ] Tin nhắn `use $<skill> to ...` gửi từ chế độ xem Chat chạy skill đó trong Codex
- [ ] tmux và psmux: sau `/new` trong terminal và tin nhắn đầu tiên, chế độ xem Chat hiện
      cuộc trò chuyện mới
- [ ] tmux và psmux: khi chế độ xem Chat đang mở, `/resume` một cuộc trò chuyện cũ hơn thì cuộc trò chuyện
      đó hiện ngay, trước cả tin nhắn nào
- [ ] Herdr: khi chế độ xem Chat đang mở, `/resume` hiện cuộc trò chuyện vừa tiếp tục trước cả tin nhắn nào
      (bản thân Herdr chỉ báo id của nó ở tin nhắn đầu tiên)
- [ ] Khởi động lại server khi Codex đang giữ hai cuộc trò chuyện: không có chế độ xem Chat cho tới tin nhắn
      tiếp theo, rồi hiện cuộc trò chuyện đang trên màn hình
- [ ] tmux: hộp thoại phê duyệt (chạy lệnh, sửa file) hiện thành thẻ chỉ đọc với "Hãy
      trả lời hộp thoại này trong terminal."
- [ ] Herdr: các nút trên thẻ phê duyệt chọn đúng lựa chọn, "Hủy (Esc)" gửi Escape
- [ ] Các hộp thoại khác của Codex (bộ chọn model, ...) chỉ đọc trên cả hai backend
- [ ] Windows: `codex` thường (daemon của nó là tiến trình con `codex.exe app-server`) không có chế độ xem Chat;
      `codex --no-daemon` có chế độ xem Chat sau tin nhắn đầu tiên
- [ ] Windows: Codex khởi động từ PowerShell chạy quyền quản trị không có chế độ xem Chat; log có nhiều nhất một
      dòng `holds no single rollout`

### Khởi động agent (Herdr)

Linux, Herdr 0.8.2 trở lên, `termote-dev serve --mux herdr` (hoặc `termote start --mux herdr`).

- [ ] Pane đang rảnh có chế độ xem Chat với ô soạn tin khởi động, chip agent của nó liệt kê "Claude Code",
      "Codex" và "OpenCode" (menu mở đè lên chip, agent đã chọn có dấu tích); pane
      đang chạy `vim` thì không có; psmux không có và `POST …/agent/start` trả 501
- [ ] Claude Code: `claude` chạy, trạng thái chuyển từ `starting` sang `ready`, cuộc trò chuyện hiện ra; tin nhắn
      đầu tiên gõ trong ô soạn tin khởi động hiện ngay kèm dòng đang làm cho tới khi Herdr báo phiên (ghi lại mất
      bao lâu), rồi hiện trong cuộc trò chuyện
- [ ] Codex: tiến trình chạy dưới dạng `codex --no-daemon` với tin nhắn đầu tiên làm prompt; chế độ xem
      Chat hiện cuộc trò chuyện
- [ ] Đang gõ dở `echo hi` rồi khởi động: chỉ agent chạy. Tương tự ở dấu nhắc `PS2` (`echo \`
      Enter) và bên trong `cat <<EOF`
- [ ] Thư mục mới mà Claude Code hỏi có tin cậy thư mục không: chế độ xem Chat vẫn giữ, thẻ tin cậy
      trả lời câu hỏi đó, rồi tin nhắn đầu tiên tới Claude Code
- [ ] `PATH` không có `codex`: `exited` trong vài giây, toast cảnh báo kèm Mở terminal;
      khởi động lại ngay thì báo Herdr vẫn đang giữ lần khởi động trước (409 `start_pending`, không gõ
      gì), và chạy được khi đã qua 30 giây
- [ ] `curl` POST tới pane đang chạy `vim` → 409 `pane_busy`, không gõ gì (màn hình không đổi)
- [ ] Hai thiết bị khởi động cùng lúc: một bên nhận 200, bên kia 409 `starting` và theo cùng lần khởi động đó
- [ ] `curl` `{"kind":"bash"}` → 400 `invalid_kind`; `{"kind":"claude","args":["--help"],"name":"x"}` → agent vẫn
      khởi động nhưng bỏ qua các trường thừa, `herdr agent list` hiện bí danh `termote-claude-…`
- [ ] Tắt một Claude Code đang làm (`C-c C-c`) rồi khởi động cái mới: không có thông báo "Agent đã xong"
- [ ] `/exit` trong một agent khi chế độ xem Chat của nó đang mở: vẫn ở chế độ xem Chat và lại có ô soạn tin
      khởi động (không còn quay về Terminal)

Windows, Herdr 0.8.2 trở lên, shell của pane là pwsh, `termote start --mux herdr`.

- [ ] Pane pwsh đang rảnh có chế độ xem Chat với ô soạn tin khởi động; tin nhắn đầu tiên khởi động Claude
      Code mà không dùng nó làm prompt (409 `prompt_unsupported_shell`, gửi lại không kèm prompt), rồi Chat
      gửi tin nhắn đó khi Claude Code sẵn sàng; lần khởi động tới `ready`, hoặc `blocked` ở hộp thoại tin cậy thư mục (trả lời trong chế độ xem Chat)
- [ ] Đang chạy `ping -t 127.0.0.1`, `nvim` và một `cmd` lồng nhau, rồi
      `curl` POST → 409 `pane_busy` và chương trình vẫn chạy (không có Ctrl+C nào tới nó)
- [ ] `Read-Host` đang chờ, hoặc chữ gõ dở, rồi khởi động: dấu nhắc được xóa và chỉ
      agent chạy (cả với `Start-Sleep 60` và vòng lặp `while ($true) {}`)
- [ ] `Start-Job { Start-Sleep 300 }` đang chạy: 409 `pane_busy` (mặc định từ chối khi không chắc); sau `Remove-Job -Force`
      pane rảnh trở lại
- [ ] `curl` `{"kind":"codex"}` khởi động `codex --no-daemon`; `caps.agentStartCodex` của snapshot là true

### Khởi động agent (tmux, Zellij, hc)

Linux/macOS với tmux và với Zellij (`termote start --mux tmux|zellij`); Windows với hc
(`termote start --mux hc`, shell của pane là pwsh).

- [ ] Pane đang rảnh có chế độ xem Chat với ô soạn tin khởi động, chip agent của nó liệt kê
      "Claude Code", "Codex" (nơi Codex có chế độ xem Chat) và "OpenCode"; pane đang chạy `vim`
      thì không có
- [ ] Claude Code: tin nhắn đầu tiên gõ trong ô soạn tin hiện ngay kèm dòng đang làm; pane hiện `claude` được gõ ở
      dấu nhắc, đọc tin nhắn từ file prompt của nó (nội dung tin nhắn không bị gõ ra dấu nhắc), trạng thái chuyển từ
      `starting` sang `ready`, và cuộc trò chuyện hiện tin nhắn đó
- [ ] Codex: `codex '--no-daemon'` được gõ với tin nhắn làm prompt và cuộc trò chuyện của nó hiện ra.
      OpenCode: `opencode '--session' 'ses_…'` được gõ và chế độ xem Chat của nó hiện ra. Trên hc với pwsh,
      prompt bị từ chối: Codex và OpenCode khởi động không kèm prompt và chế độ xem Chat hiện
      tin nhắn kèm nút Sao chép để gửi trong terminal
- [ ] Đang gõ dở `echo hi` rồi khởi động: chỉ agent chạy (cả ở dấu nhắc `PS2`)
- [ ] Thư mục mà Claude Code hỏi có tin cậy không: `blocked`, chế độ xem Chat hiện thẻ tin cậy;
      từ chối thì tin nhắn đầu tiên quay lại thành bản nháp trong ô soạn tin
- [ ] `PATH` không có `claude`: `exited` khoảng 4 s sau khi khởi động, có toast cảnh báo; khởi động
      lại thì chạy ngay (ngoài Herdr không có `start_pending`)
- [ ] `curl` POST tới pane đang chạy `vim` → 409 `pane_busy`, không gõ gì, `vim` vẫn chạy
- [ ] Hai thiết bị khởi động cùng lúc: một bên nhận 200, bên kia 409 `starting`
- [ ] tmux: pane đang ở copy mode → 409 `pane_busy`; psmux: `caps.agentStart` là false

### Chế độ quyền và tham số bổ sung

- [ ] Bấm chip chế độ ở ô soạn tin khởi động. Claude Code có Hỏi trước, Lập kế hoạch, Tự chấp nhận sửa file, Tự động và Bỏ qua mọi
      quyền; Codex có Mặc định, Chỉ đọc, Ghi trong workspace và Bỏ qua mọi quyền; OpenCode có Mặc định và Tự duyệt
- [ ] Khởi động Claude Code ở Hỏi trước: dòng lệnh có `--permission-mode manual`, và agent hỏi bạn trước khi sửa file đầu tiên, dù
      tài khoản Claude của bạn mặc định là auto
- [ ] Đổi chế độ ở Cài đặt → Quyền, khối "Khởi động từ Chat", dòng Claude Code: lần khởi động sau và khi bấm Tiếp tục đều dùng chế độ này. Thiết
      bị khác không bị ảnh hưởng
- [ ] Chọn Bỏ qua mọi quyền: Chat hiện cảnh báo của Claude Code thành thẻ, bạn chấp nhận thì agent mới chạy
- [ ] `termote agents start --mode` chỉ nhận `default`, `plan` và `read-only`; đưa `bypass` vào thì bị từ chối
- [ ] Với việc có cấu hình chạy ở chế độ bypass: `start --job <id>` báo việc đang chờ bạn duyệt và không mở gì. Duyệt trên PWA rồi chạy lại
      khi Tự động đang tắt: lệnh in "in bypass mode" và agent khởi động. Nếu đóng hộp thoại tin cậy lúc khởi động thì thẻ yêu cầu bạn duyệt lại
- [ ] Với việc có `--after-check`: `start --job <id>` nêu rõ việc đang chờ gì cho tới khi việc trước qua kiểm tra, kể cả khi
      việc trước được đặt `job set --state done`. Sau đó agent khởi động trong worktree ở đúng commit đã đạt
- [ ] Commit thêm trong worktree của một việc đã đạt kiểm tra và đang chờ xem lại: việc sau báo kết quả đã thay đổi, `start --job`
      bị từ chối với cùng lý do; bấm **Cho việc sau chạy tiếp** thì việc sau bắt đầu từ commit mới
- [ ] Ở Cài đặt → Quyền, khối "Khởi động từ CLI", dòng Claude Code ban đầu là Tự động: chạy `termote agents start
      --workspace <id> --kind claude` không có `--mode` thì lệnh báo "in auto mode". Đổi sang Hỏi trước: agent khởi động sau đó hỏi bạn trước lệnh đầu tiên
- [ ] Trong ứng dụng desktop, mở Cài đặt → Khởi động agent và lưu `--model=<name>`: chip chế độ có thêm `+1`. Không lưu được
      `--permission-mode=plan`, cũng như từ nào không bắt đầu bằng `-`
- [ ] Lưu một tham số mà agent không hiểu rồi khởi động: agent không chạy được, bấm "Thử lại không kèm tham số bổ sung" thì chạy

---

## File và Thay đổi

Chạy trên tmux (Linux/macOS), psmux (Windows) và Herdr.

- [ ] psmux: thanh tiêu đề trên máy tính có File và Thay đổi, menu chế độ xem trên điện thoại cũng liệt kê hai mục này; cả hai
      hiện repo của pane và đi theo `cd`, `Set-Location` và `pushd` trong pwsh 7, và `cd /d` trong
      cmd.exe, khi thư mục mới giữ nguyên được 2 s
- [ ] psmux: hai phiên, mỗi phiên ở một repo khác (cả hai pane đều là `%1` ở đó): File của mỗi pane
      hiện đúng repo của nó, khi cả hai chế độ xem đang mở trên hai thiết bị
- [ ] psmux: `cmd /c "cd /d C:\Windows && timeout 30"` chuyển thư mục gốc sang `C:\Windows` sau 2 s và
      quay lại khi lệnh kết thúc; Windows PowerShell 5.1 (`powershell.exe`) giữ thư mục lúc khởi động
      sau `cd`, chế độ xem không báo lỗi
- [ ] psmux: thư mục có `#`, `%`, dấu cách và ký tự tiếng Việt hoặc tiếng Nhật mở được; thư mục UNC
      (`Set-Location \\localhost\c$\Windows`) hiện `directory not available`; muốn mở được thì
      `termote start --allow-path \\localhost\c$\Windows` để thêm nó làm một Place

### File

- [ ] Máy tính: nút "File" và "Thay đổi" trên thanh tiêu đề mở chế độ xem tương ứng trong panel bên, bấm
      lần nữa thì đóng; điện thoại: cả hai nằm trong menu chế độ xem
- [ ] Cây thư mục bắt đầu từ gốc git repo của pane, không có repo thì từ thư mục của pane; bấm Làm mới thì đọc lại
- [ ] File bị sửa bên ngoài Termote: Làm mới hiện nội dung mới trong tab đang xem, không nháy
      Đang tải; tab khác hiện nội dung mới khi được chọn; file đang sửa vẫn giữ bản nháp
- [ ] Thư mục mở và đóng bằng cách bấm và bằng phím mũi tên; Enter hoặc bấm thì mở file
- [ ] File hiện kèm số dòng và kích thước; "Sao chép đường dẫn" và "Xuống dòng" chạy đúng; Back quay
      về cây thư mục
- [ ] File nhị phân hoặc file trên 4 MiB hiện "Không xem trước được (file nhị phân, file đặc biệt hoặc lớn hơn
      4 MiB)"; file văn bản từ 1 tới 4 MiB vẫn hiện, nhưng không có "Sửa"; file 140.000 dòng
      mở ngay trên máy tính bảng và cuộn được tới dòng cuối
- [ ] `.env` (icon ổ khóa trong cây) hỏi "Hiện file này?" trước: Hủy thì đóng tab của nó, Hiện thì
      hiện; chuyển tab rồi quay lại vẫn hiện, đóng tab rồi mở lại thì hỏi
      lại
- [ ] `.git` không mở được ("Không hiện được thư mục này")
- [ ] Thùng rác (thiết bị quyền đầy đủ, server có thùng rác): nút Thùng rác trên đầu File (cả khi đang mở file, và
      trong một Place) liệt kê những gì đã xóa trong lúc thư mục này là gốc, mới nhất trước, kèm thư mục, loại, thời
      điểm, kích thước và "Tự xóa chậm nhất vào …"; thiết bị chỉ xem không có nút này
- [ ] Thùng rác: xóa một file, mở Thùng rác, Khôi phục → file quay lại cây và rời khỏi danh sách; `.env` thì hỏi
      trước; Xóa vĩnh viễn hỏi lại (focus sẵn ở Hủy) và xóa hẳn
- [ ] Thùng rác: bỏ một thay đổi trong Thay đổi, rồi Khôi phục "Thay đổi đã bỏ" của nó từ Thùng rác → nội dung quay
      lại, tab đang mở của file đó và Thay đổi đọc lại; nếu đã sửa file trước đó, thì không khôi phục được
      ("đã đổi từ lúc đọc")
- [ ] Thùng rác: đang mở bảng trên thiết bị A, xóa một file trên thiết bị B, rồi Dọn sạch thùng rác trên A →
      file của B vẫn nằm trong thùng rác (và Hoàn tác của B vẫn chạy); chỉ các mục A đang hiện bị xóa
- [ ] Thùng rác: file bị xóa trước khi `cd` vào thư mục con thì không hiện ở đó, chỉ hiện khi pane
      quay lại thư mục đầu

### Tới định nghĩa (máy tính)

- [ ] Trong file Go, JavaScript, TypeScript hoặc Python, giữ Ctrl (Cmd trên Mac) rồi trỏ vào một tên: tên đó được gạch chân, bấm vào
      thì tới chỗ khai báo, dù ở cùng file hay file khác. Đang sửa file cũng dùng được
- [ ] Nếu tên được khai báo ở nhiều nơi, có danh sách để chọn; nếu không tìm ra, có dòng
      `Không tìm thấy định nghĩa của <tên>`
- [ ] Nhấn Alt+Left và Alt+Right (Mac: Ctrl+- và Ctrl+Shift+-) để quay lại hoặc đi tới giữa những chỗ vừa xem
- [ ] Bấm kèm Ctrl/Cmd+Shift, hoặc bấm chuột giữa, thì chỗ khai báo mở trong tab mới. Trên Linux, bấm chuột giữa không làm nội dung
      đang bôi đen bị dán vào file

### Mở file thành tab

- [ ] Máy tính: bấm thì mở file trong tab xem trước (tên in nghiêng), lần bấm sau thay thế nó;
      nhấp đúp (trên cây hoặc tab), Sửa hoặc "Giữ tab" thì giữ tab; file đã mở thì hiện tab của nó
- [ ] Chuyển tab thì lấy lại vị trí cuộn (code, Markdown, bảng, trình soạn thảo) và bản nháp
- [ ] Đóng tab có thay đổi chưa lưu thì hỏi "Bỏ thay đổi?"; bấm chuột giữa hoặc Delete thì đóng tab; mở file thứ 11
      thì đóng tab sạch lâu nhất chưa dùng, tab có bản nháp thì giữ lại
- [ ] Máy tính: kéo một tab file qua tab khác; các tab còn lại trượt sang bên, thả ra thì giữ thứ tự mới
      (cả sau khi tải lại), Escape giữa lúc kéo đưa tab về chỗ cũ, bấm mà không kéo vẫn hiện
      tab; Alt+Left/Right dời tab đang focus; File luôn đứng đầu; các tab diff của Thay đổi cũng kéo được
- [ ] Bấm chuột phải vào một file, một thư mục, vùng trống của cây, thư mục gốc trống, một tab file (máy tính) và
      một dòng của Thay đổi: mỗi chỗ mở menu riêng ngay tại con trỏ, không phải menu của trình duyệt; Shift+F10 và
      nhấn giữ thì mở menu cạnh dòng đó
- [ ] Sao chép đường dẫn tương đối/tuyệt đối cho đúng chữ; Chèn @path vào terminal gõ nó vào
      pane mà không Enter (tính từ thư mục của pane sau khi `cd`); Thư mục mới tạo một thư mục trống,
      hiện ở trạng thái mở; Tải file lên đây ghi vào đúng thư mục đó; chỉ xem thì chỉ có các mục sao chép
- [ ] Ctrl/Cmd+bấm hoặc bấm chuột giữa vào link Markdown thì mở tab mới; bấm thường thì đi tiếp
      trong cùng tab và Back quay lại
- [ ] Điện thoại: không có thanh tab; "File đang mở (N)" trên thanh của file và phía trên cây mở một bảng để
      chuyển, giữ và đóng tab; nhấn giữ link Markdown thì mở tab mới; không có gì cuộn
      ngang ở 360 px
- [ ] File bị xóa bên ngoài Termote vẫn giữ tab kèm "Không tìm thấy file" và "Đóng tab", tên của nó bị gạch ngang
      trên thanh tab (rê chuột lên thấy "— Không tìm thấy file"); khi pane chuyển sang thư mục khác, các tab sạch
      đóng lại và các tab có bản nháp thì hỏi (Bỏ thay đổi và đóng / Giữ lại)
- [ ] `cd` ra khỏi thư mục gốc trong pane, rồi Làm mới một lần: toast "Thư mục của pane đã đổi"
      và cây hiện ngay thư mục gốc mới; không Làm mới thì cây giữ nguyên

### Thay đổi

- [ ] Tiêu đề hiện nhánh; file được nhóm thành Xung đột, Đã stage, Thay đổi, Chưa theo dõi, mỗi nhóm có số lượng,
      mỗi file có chữ cái trạng thái
- [ ] File đã stage rồi lại bị sửa hiện ở cả Đã stage và Thay đổi, mỗi chỗ mở diff riêng
- [ ] Diff hiện các hunk với dòng thêm/bớt và "Đã stage" hoặc "Chưa stage"; file đổi tên hiện
      `old → new`
- [ ] Điện thoại hiện một cột số dòng, máy tính hai cột
- [ ] `.env` bị sửa thì hỏi "Hiện file này?" trước khi hiện diff
- [ ] Thay đổi làm trong terminal hiện trong vòng 5 giây; commit (hoặc stage) phía đang mở
      thì tab đó đóng kèm "<file> không còn thay đổi"; tab đang sửa thì vẫn giữ
- [ ] Ngoài git repo: "Không phải git repository: <dir>"; cây sạch: "Không thay đổi"
- [ ] Máy tính: diff mở thành tab sau tab "Thay đổi": bấm thì mở tab xem trước, nhấp đúp
      (trong danh sách hoặc trên tab) hoặc Sửa thì giữ tab; phía đã stage và chưa stage của một file là hai tab,
      tab đã stage tên là "(đã stage)"
- [ ] Sửa ở một tab, chuyển sang tab khác rồi quay lại: trình soạn thảo và bản nháp vẫn còn;
      chuyển tab thì lấy lại vị trí cuộn của diff; đóng tab đang sửa thì hỏi "Bỏ thay đổi?"
- [ ] Điện thoại: không có thanh tab; "File đang mở (N)" phía trên danh sách và trên thanh của diff mở bảng

### Sửa file

- [ ] File văn bản có nút "Sửa" (bút chì); bấm vào thì nội dung hiện trong một ô, kèm "Hủy sửa" và "Lưu"; file `.md`
      hiện văn bản gốc kể cả khi đang bật xem trước
- [ ] Sửa một dòng trong front matter của `docs/records/*.md` trên điện thoại, Lưu: toast "Đã lưu", và
      trên máy host chỉ dòng đó đổi (`git diff`); file xuống dòng bằng `\r\n` vẫn giữ kiểu đó
- [ ] Nội dung chưa đổi thì nút Lưu mờ đi; Ctrl+S (Cmd+S) lưu; Hủy hoặc Back khi có thay đổi thì hỏi "Bỏ thay đổi?"
- [ ] Sửa, rồi đổi file trong terminal, rồi Lưu: "File trên server đã thay đổi từ lúc bạn mở";
      nội dung vẫn giữ; "Sao chép nội dung của tôi" sao chép nó, "Tải lại" hiện bản trên máy host
- [ ] Chuyển chế độ xem (hoặc đóng rồi mở lại panel) trong lúc sửa vẫn giữ nội dung
- [ ] Không có "Sửa" với symlink, file trộn nhiều kiểu xuống dòng, ảnh, file trên 1 MiB, hoặc
      file `chmod 444` (lưu vào đó: "Server không có quyền ghi file này")
- [ ] `.env`: Sửa chỉ xuất hiện sau khi bấm "Hiện"; lưu thì không hỏi lại
- [ ] Thay đổi: có "Sửa" trên file văn bản đã sửa hoặc chưa theo dõi ("Sửa file trong thư mục làm việc" ở phía
      đã stage), không có trên file đã xóa, ảnh hay diff nhị phân; sau khi Lưu, diff chưa stage
      hiện nội dung mới; sửa file về đúng bản trong index thì hiện danh sách và "<file> không
      còn thay đổi"
- [ ] Không còn file `.termote-edit-*` nào nằm cạnh file đã lưu
- [ ] (Khi đã có vai trò chỉ xem, #236) thiết bị chỉ xem không có "Sửa", và `PUT files/content` từ chối vai trò đó;
      chưa có vai trò đó thì chỉ unit test kiểm mục này

### Xem trước Markdown

- [ ] File `.md` mở ra ở dạng xem trước; nút "Xem trước" (con mắt) chuyển sang văn bản gốc và ngược lại, và lựa chọn
      được giữ cho file Markdown tiếp theo và sau khi tải lại
- [ ] Link tương đối mở file đó trong cùng tab (Back quay về file trước); link `#heading` cuộn tới heading đó; link
      `http(s)` mở trong tab mới; link trỏ ra ngoài thư mục gốc của pane chỉ hiện thành chữ thường
- [ ] Khối code nằm giữa hai dòng ba dấu nháy ngược được tô màu, có nhãn ngôn ngữ và nút "Sao chép code"
- [ ] HTML thô (`<b>`, `<script>`) hiện thành chữ; ảnh hiện thành link "ảnh: ..." và không tải
      gì
- [ ] Khối `<details><summary>...</summary>` ... `</details>` mở ra khi chạm, Markdown bên trong hiện đúng định
      dạng; `<details>` thiếu `</details>` hiện thành chữ
- [ ] Trong ô bảng, `<br>` ngắt dòng, `<ul><li>a</li><li>b</li></ul>` hiện thành danh sách và
      `<details><summary>Why</summary>...</details>` mở ra khi chạm, còn hàng đang bị cắt bớt thì không bung ra
      theo; `<ul>` thiếu `</ul>` hiện thành chữ
- [ ] File Markdown trên 256 KiB mở ra là thấy ngay bản xem trước, cuộn tới đâu phần sau hiện tới đó, trên
      điện thoại cũng vậy, chữ không bị nhảy. Mục lục và liên kết `#tiêu-đề` ở gần cuối file tới đúng
      tiêu đề; Back và chuyển tab về đúng chỗ cũ; cuộn xuống thật xa rồi quay lại vẫn thấy đủ phần đầu. Tìm trong
      file báo `Đang tìm…` kèm số chỗ khớp đã có, chưa tìm hết file thì không báo `Không có kết quả`; trong lúc đó
      trang vẫn cuộn được, và nút tới chỗ khớp trước, sau vẫn tới được chỗ ở rất xa
- [ ] File chỉ gồm một bảng trên 256 KiB hiện "Quá lớn để xem trước: đang hiện văn bản gốc"
- [ ] Thay đổi: "Xem trước" của file `.md` đã sửa hiện bản xem trước của nội dung hiện tại

### Bảng CSV và TSV

- [ ] File `.csv` mở thành bảng; nút "Xem trước" (con mắt) chuyển sang văn bản gốc và ngược lại, và
      lựa chọn được giữ cho file CSV tiếp theo và sau khi tải lại, tách riêng với lựa chọn của Markdown
- [ ] CSV dùng `;` và file `.tsv` đọc đúng; giá trị trong ngoặc kép có dấu phẩy hoặc xuống dòng vẫn là một ô; tiêu
      đề đầu tiên không dính ký tự BOM
- [ ] Sắp xếp, "Lọc hàng", "Dấu phân cách" và "Hàng tiêu đề" chỉ đổi cách hiển thị (`git status`
      không có gì)
- [ ] iPhone (Safari và ứng dụng trên màn hình chính): hàng tiêu đề vẫn ở trên cùng và số hàng ở bên trái khi cuộn
      theo cả hai chiều; "Bản ghi" hiện mỗi lần một hàng và trang không cuộn ngang
- [ ] File CSV 1 MiB mở và cuộn mượt; dấu nháy mở mà không đóng thì hiện
      "Dấu nháy ở dòng N chưa đóng: đang hiện văn bản gốc"
- [ ] Sửa trên bảng: chạm một ô, sửa, Áp dụng, Lưu; `git diff` chỉ có ô đó đổi (file CRLF vẫn là CRLF);
      "Thêm hàng phía dưới", "Thêm hàng ở cuối" và "Xóa hàng" chạy đúng, Hoàn tác (Ctrl+Z) và Làm lại (Ctrl+Shift+Z)
      cũng vậy
- [ ] Đổi file từ terminal trong lúc sửa (thêm một hàng phía trên hàng đang sửa): Lưu báo
      file đã đổi; "Tải lại và áp dụng lại" đặt chỗ sửa vào đúng hàng; hàng đã bị xóa được liệt kê
- [ ] iPhone: bảng sửa ô mở phía trên bàn phím và với tới được Áp dụng; trang không cuộn ngang trong lúc sửa
- [ ] Kéo vạch ở mép phải tên cột bằng chuột: chỉ cột đó đổi độ rộng,
      không sắp xếp gì; nhấp đúp vào vạch thì cột co vừa nội dung; Tab tới vạch, Left/Right chỉnh từng nấc và
      Enter co vừa
- [ ] iPhone: kéo vạch bằng ngón tay (bảng không cuộn trong lúc đó), chạm đúp để co cột vừa nội dung, và bảng không
      bị sắp xếp theo cột đó
- [ ] "Cột": "Co giãn cột vừa nội dung", "Đặt lại độ rộng", và "Xuống dòng" trên một cột có giá trị dài hoặc nhiều
      dòng: tối đa ba dòng mỗi ô, `↵` vẫn giữ, mọi hàng cao hơn, PageDown và phím mũi tên
      vẫn tới đúng hàng; tắt đi thì các hàng trở lại chiều cao cũ
- [ ] "Cột" → "Số dòng" 6 trên một ô xuống dòng có sáu dòng thì hiện đủ sáu; 10 trên ô mười hai dòng thì hiện
      mười, rồi cắt; hàng đầu tiên đang thấy vẫn ở trên cùng; lựa chọn vẫn giữ sau khi xem tab khác
      rồi quay lại
- [ ] Máy tính (chuột), một file bạn sửa được, đang chỉ xem: bấm vào ô chỉ chọn ô đó (không có
      ô nhập, không hỏi gì); nhấp đúp → bắt đầu sửa, một ô nhập mở trong ô đó; Enter đặt
      giá trị, Shift+Enter xuống dòng, Escape bỏ phần vừa gõ và vẫn ở chế độ sửa, Tab và
      Shift+Tab đi dọc hàng và sang hàng kế tiếp, Ctrl+Z trên bảng thì hoàn tác, Ctrl+S trong
      ô nhập thì lưu; F2 trên ô đang focus thì mở ô nhập của nó
- [ ] Máy tính: gõ vào ô nhập của một ô, rồi cuộn ô đó ra khỏi tầm nhìn hoặc bấm chỗ khác: giá trị được
      đặt; ⤢ mở bảng sửa ô với giá trị đã gõ, "Thêm hàng phía dưới" và "Xóa hàng" chạy đúng; giá trị
      trên 1024 ký tự hoặc có `⟨U+202E⟩` thì mở bảng sửa ô
- [ ] Máy tính: trên ô đang focus, Home và End tới cột đầu và cột cuối của hàng,
      Ctrl+Home và Ctrl+End (Cmd trên Mac) tới ô đầu và ô cuối của bảng theo thứ tự đã sắp xếp và
      lọc, cuộn ô đó vào tầm nhìn
- [ ] Máy tính, một file bạn sửa được: gõ `a` trên một ô → ô nhập của nó mở ra với `a` (nếu đang chỉ xem thì
      bắt đầu sửa trước), Enter đặt giá trị, Escape giữ giá trị cũ; gõ bằng IME
      (Telex tiếng Việt, tiếng Nhật) trên một ô: chữ vào ô nhập (ký tự ghép đầu tiên
      có thể phải gõ lại)
- [ ] Máy tính, đang sửa: Delete và Backspace xóa ô đang focus, một lần Ctrl+Z đưa giá trị trở lại;
      Lưu, rồi `git diff` chỉ có ô đó đổi
- [ ] iPhone: chạm vào ô vẫn mở bảng sửa ô, dù đang xem hay đang sửa, không mở ô nhập ngay trong ô
- [ ] ⋯ của cột → "Ghim cột" trên cột đầu tiên của một bảng rộng hơn màn hình: khi cuộn
      ngang, cột đầu và tên của nó vẫn nằm cạnh số hàng (Chrome, Safari trên máy tính);
      ô đang sửa trong cột đó hoặc cột khác hiện trọn vẹn, đè lên các hàng bên dưới; lựa chọn vẫn giữ
      sau khi xem tab khác rồi quay lại, và mất khi đổi "Dấu phân cách" hoặc "Hàng tiêu đề"
- [ ] iPhone (375px), ghim một cột đầu rộng: cột đó cuộn cùng các cột khác, bảng vẫn
      cuộn ngang được
- [ ] Bảng đang chỉ xem, ⋯ của cột → "Ghim cột" trên cột thứ ba: cột đứng yên cho tới khi cuộn tới, rồi dính cạnh số
      hàng và các cột trước nó trượt bên dưới; "Cột" có "Bỏ ghim <name>" để bỏ ghim; ghim cột khác thì chuyển ghim
      sang cột đó; "Bỏ ghim cột" và "Ẩn cột" trong ⋯ chạy đúng, ẩn cột đang ghim thì cột đó cũng thôi ghim
- [ ] "Cột" → "Hiện": bỏ tích hai cột: hai cột đó không còn trong bảng và trong Bản ghi ("2 cột bị ẩn"); lọc theo
      một giá trị chỉ có ở cột đang ẩn vẫn giữ hàng đó; phím mũi tên và Tab trong ô bỏ qua các cột đó; không bỏ tích
      được cột cuối cùng đang hiện; "Hiện tất cả" đưa chúng trở lại; lựa chọn vẫn giữ sau khi xem tab khác rồi quay
      lại, và mất khi đổi "Hàng tiêu đề"
- [ ] Máy tính, bảng đang chỉ xem: Ctrl+F (Cmd+F trên Mac) trên một ô mở ô "Tìm trong bảng", gõ được ngay; gõ một
      giá trị có trong ba hàng: "1 of 3", ba ô được tô màu, ô đầu có viền, số hàng không đổi; Enter và Shift+Enter
      đi vòng, có cuộn theo; F3 và Shift+F3 trên một ô chuyển focus tới kết quả khớp; Escape đóng ô tìm, focus nằm ở
      kết quả hiện tại; rồi F3 mở lại ô tìm ở kết quả tiếp theo
- [ ] Ô tìm: "Aa", "ab" có khung và ".*" (thử `^b.t`); `(` hiện "Mẫu không hợp lệ"; khi có một cột
      đang ẩn thì không tìm thấy giá trị của nó và ô tìm ghi "Không tìm trong các cột đang ẩn"; ký tự
      `U+202E` gõ vào hiện thành `⟨U+202E⟩` dưới ô tìm; Ctrl+F trong "Lọc hàng" hoặc trong ô nhập của một ô là
      chức năng tìm của trình duyệt
- [ ] Ô tìm trên file CSV 1 MiB: đang gõ vào ô tìm mà cuộn thì vẫn mượt; `(a+)+$` với ".*" trên một giá trị dài toàn
      chữ `a` hiện "Tìm quá lâu" sau 10 giây (30 giây ở lần tìm đầu) và trang không bị đơ
- [ ] Đang sửa và ô tìm đang mở: sửa một ô khớp để nó không còn khớp: số đếm giảm
      và viền chuyển sang kết quả tiếp theo; F3 trong ô nhập của một ô thì đặt giá trị rồi mới chuyển
- [ ] Máy tính, đang sửa: ⋯ của tên cột (hoặc bấm chuột phải, Shift+F10 trên một ô) → "Chèn
      cột bên phải": gõ tên cột, Enter; điền một ô của cột đó; "Xóa cột" trên một cột khác báo
      bao nhiêu giá trị sẽ mất, Xóa cột; Lưu, rồi `git diff`: mỗi hàng có thêm một dấu phân cách ở chỗ
      cột mới chèn vào và mất ô của cột bị xóa, các ô có ngoặc kép vẫn giữ ngoặc kép, CRLF vẫn giữ; Ctrl+Z
      đi lùi từng bước
- [ ] Máy tính, đang sửa: F2 hoặc nhấp đúp vào tên cột thì đổi tên ngay tại chỗ; "Chèn hàng
      phía trên" trong bảng sửa ô hoặc trong menu của một ô thêm hàng trước ô đó; độ rộng, xuống dòng và
      các cột ẩn vẫn ở đúng cột của chúng sau khi thêm hoặc xóa một cột
- [ ] Đang sửa, thêm một cột, rồi đổi file từ terminal (thêm một cột ở đầu và một hàng): Lưu báo file đã đổi;
      "Tải lại và áp dụng lại" đặt cột mới cạnh đúng cột cùng tên; còn nếu trong terminal bạn đổi tên chính cột đó,
      thao tác thêm cột nằm trong danh sách chưa áp dụng
- [ ] Máy tính: Shift+phím mũi tên, Shift+bấm và kéo chuột chọn một vùng (được tô màu); Escape hoặc bấm chỗ khác thì
      bỏ chọn; Ctrl+C, rồi dán vào Google Sheets, Excel hoặc LibreOffice: đúng các ô đó, giá trị nhiều dòng nằm
      trong một ô; cột đang ẩn không được sao chép
- [ ] Máy tính, đang sửa: sao chép một khối 2×2 từ một bảng tính, Ctrl+V trên một ô: bốn ô
      đổi, một lần Ctrl+Z đưa chúng trở lại; Lưu, rồi `git diff` chỉ có các ô đó đổi; khối quá
      rộng thì bị từ chối; khối quá dài thì hỏi "Thêm N hàng ở cuối?"; khi đang sắp xếp thì bị từ chối
- [ ] Máy tính, đang sửa: sao chép một ô, chọn một vùng 3×2, Ctrl+V: cả sáu ô nhận giá trị đó; sao chép một hàng hai
      ô vào vùng 3 hàng × 2 cột: hàng nào cũng nhận; dán vào vùng 3 cột thì khối chỉ dán một lần, từ ô trên cùng bên
      trái
- [ ] Máy tính, đang sửa: chọn một vùng 2×3, Delete: cả sáu ô bị xóa trống, một lần Ctrl+Z đưa
      chúng trở lại; khi đang sắp xếp, Backspace trên một vùng xóa trống các ô đang hiện ở đó; Lưu, rồi `git diff`
      chỉ có các ô đó đổi
- [ ] Qua HTTP thường trên LAN (`--lan`, không Tailscale): Ctrl+C và Ctrl+V trên bảng vẫn
      chạy
- [ ] macOS (Chrome và Safari), không chọn chữ nào: Cmd+C trên một vùng, rồi dán vào bảng tính:
      đúng các ô đó; Cmd+V trên một ô khi đang sửa thì dán khối, và focus vẫn ở
      ô đó
- [ ] Độ rộng và xuống dòng trở về mặc định khi đổi "Dấu phân cách" hoặc "Hàng tiêu đề", vẫn giữ sau khi
      sửa một ô, và vẫn giữ sau khi xem tab khác rồi quay lại (cùng hàng đầu)
- [ ] Bấm số hàng: Bản ghi mở ở đúng hàng đó (kể cả sau khi sắp xếp); tắt Bản ghi thì
      bảng hiện lại ở chỗ cũ

### Ảnh

- [ ] PNG, JPEG, GIF và WebP mở thành ảnh kèm "<width>×<height> · <size>"; file văn bản
      đổi đuôi thành `.png` hiện "Không xem trước được (không phải ảnh PNG, JPEG, GIF, WebP hay SVG)"
- [ ] Ảnh trên 10 MiB hiện "Lớn hơn 10 MiB"; con trỏ Git LFS hiện "File lưu bằng Git LFS:
      repo chỉ giữ con trỏ tới file"
- [ ] File `.svg` mở ở dạng văn bản gốc; nút "Ảnh" hiện hình, và lựa chọn được giữ cho
      file SVG tiếp theo và sau khi tải lại; mở thẳng `/api/mux/panes/<id>/files/raw?path=<x>.svg`
      thì file được tải xuống và không chạy script nào
- [ ] Tên nhạy cảm (`secrets.png`) hỏi "Hiện file này?" trước
- [ ] Thay đổi: ảnh đã sửa hiện "Trước · Index" và "Sau · Thư mục làm việc" (đã stage: "HEAD"
      và "Index"), cạnh nhau trên máy tính, xếp chồng trên điện thoại; ảnh mới hiện "Mới thêm", ảnh
      đã xóa hiện "Đã xóa"; đổi tên đã stage thì ghi đường dẫn cũ
- [ ] Thay đổi: thay ảnh trong terminal, rồi Làm mới, thì hiện ảnh mới; chỉ chờ chu kỳ
      poll 5 giây thì không tải lại

### Panel bên (máy tính)

- [ ] Kéo mép trái của panel thì đổi độ rộng, thả ra thì terminal mới co giãn một lần; nhấp đúp thì đặt lại độ rộng;
      độ rộng vẫn giữ sau khi tải lại
- [ ] Focus vào tay nắm: phím mũi tên chỉnh từng nấc, Home/End đưa tới giới hạn
- [ ] Terminal luôn giữ ít nhất 360px cạnh panel
- [ ] "Phóng to panel" che terminal; "Khôi phục cỡ panel" hoặc Escape đưa terminal trở lại
- [ ] "Ẩn sidebar và hàng tab" ẩn luôn thanh bên, thanh tiêu đề và dải pane; bấm lần nữa thì cả ba hiện lại và panel
      vẫn phóng to; Escape khôi phục tất cả và thanh bên vẫn đổi độ rộng được
- [ ] Thu hẹp cửa sổ tới độ rộng điện thoại thì chế độ xem đang mở chuyển sang vùng chính

---

## Cử chỉ trên điện thoại

Test trên thiết bị di động thật:

| Cử chỉ            | Kết quả mong đợi                                           | Trạng thái |
| ----------------- | ---------------------------------------------------------- | ---------- |
| Vuốt trái         | Ctrl+C                                                     | [ ]        |
| Vuốt phải         | Tab                                                        | [ ]        |
| Kéo lên           | Cuộn xuống, theo ngón tay (tmux: mỗi lần vuốt một trang)   | [ ]        |
| Kéo xuống         | Cuộn lên, theo ngón tay (tmux: mỗi lần vuốt một trang)     | [ ]        |
| Hất lên/xuống     | Lịch sử tiếp tục trôi, chậm dần, dừng ở lần chạm tiếp theo | [ ]        |
| Nhấn giữ          | Dán                                                        | [ ]        |
| Chụm hai ngón vào | Giảm cỡ chữ                                                | [ ]        |
| Chụm hai ngón ra  | Tăng cỡ chữ                                                | [ ]        |
| Chạm              | Focus vào terminal                                         | [ ]        |

### Cuộn và copy mode

- [ ] Cuộn lên/xuống hoạt động như Page Up/Down khi bật copy mode
- [ ] Thanh công cụ, trên điện thoại: giữ một phím mũi tên hoặc Backspace thì sau khoảng 0,4 giây phím lặp lại, và dừng khi nhấc
      ngón tay, trượt ra khỏi phím hoặc cuộn hàng phím; chạm nhanh chỉ gửi một phím; Esc, Tab và Enter không bao giờ lặp; không có
      menu nào mở ra và bàn phím ảo giữ nguyên trạng thái
- [ ] Terminal co lại vừa phía trên thanh công cụ khi bàn phím điện thoại mở (các hàng dưới cùng vẫn thấy được)
- [ ] Terminal vừa phía trên thanh công cụ ở chế độ nhập IME tiếng Việt
- [ ] Chrome trên iOS: khi các thanh công cụ của Chrome đã thu lại (bàn phím vừa mở), ứng dụng phủ tới đáy màn hình, không còn dải trống dưới ô soạn tin; khi các thanh đó hiện ra, ô soạn tin nằm ngay trên thanh công cụ dưới cùng
- [ ] Chrome trên iOS: khi bàn phím đang mở, thanh tiêu đề vẫn nằm trong tầm nhìn và ô soạn tin nằm ngay trên bàn phím
- [ ] Cử chỉ vuốt không cản trở thao tác cuộn

### Sao chép chữ (bảng Chọn chữ)

- [ ] Chrome Android: nhấn giữ trong bảng thì hiện tay nắm; Sao chép đưa phần đã chọn vào clipboard
- [ ] Safari iOS (PWA): nhấn giữ trong bảng thì hiện tay nắm và menu hệ thống; Sao chép chạy đúng
- [ ] Bảng hiện lịch sử (tmux và Herdr), Tải thêm đọc thêm, Sao chép hết sao chép toàn bộ
- [ ] Ký tự đảo chiều chữ hoặc ký tự vô hình hiện thành `⟨U+XXXX⟩`, dán ra thì vẫn là ký tự gốc
- [ ] Thiết bị chỉ xem: bảng mở từ thanh Chỉ xem, chỉ hiện màn hình, không gửi request `/text` nào
- [ ] Cài đặt > Bôi đen là sao chép: thả chuột sau khi kéo thì sao chép, kèm toast ngắn; mặc định tắt
- [ ] Bôi đen là sao chép với `tmux set -g mouse on`: kéo thường không sao chép gì và hiện toast nhắc Shift
      (Option trên Mac), mỗi lần tải trang một lần; Shift+kéo (Option+kéo trên Mac) thì chọn và sao chép
- [ ] Qua HTTP thường trên LAN (trình duyệt không coi là kết nối an toàn): vẫn sao chép được, hoặc có toast báo lỗi
      rõ ràng

### Màn hình chào và hướng dẫn nhanh

- [ ] Lần đầu vào trên một thiết bị (điện thoại và máy tính): màn hình chào hiện một lần, với backend, phiên, agent đang chờ, quyền của thiết bị và thông báo thật
- [ ] Không hiện lại sau khi tải lại trang; không hiện khi trang mở bằng link tới một pane
- [ ] Thiết bị chỉ xem không có thẻ "Tạo phiên đầu tiên" hay "Bật"
- [ ] EN | VI đổi chữ ngay; trình duyệt tiếng Việt bắt đầu bằng tiếng Việt
- [ ] Xem hướng dẫn nhanh: bốn bước trên điện thoại và trên máy tính; thanh bên đang thu gọn hoặc chỉ có một pane thì bỏ bước tương ứng
- [ ] Hướng dẫn nhanh: →, Enter, ← và Esc chạy đúng; chạm vào vùng tối không làm gì

### Gõ bằng bàn phím Android

Thử từng bàn phím trên điện thoại thật, gõ tiếng Việt: Samsung Keyboard, Gboard và SwiftKey.
Cách xem từng byte pane nhận được có trong [docs/android-device-testing.md](../android-device-testing.md).

- [ ] Gõ `abc`, Backspace, Enter: dòng lệnh còn `ab`; Backspace vẫn xóa tiếp khi đã qua đầu từ
- [ ] Telex `vieetj nam` ra `việt nam`; `xin chaof` ra `xin chào`, không mất ký tự nào
      (SwiftKey viết hoa chữ đầu của lệnh: ra `Việt nam` và `Xin chào` vẫn là đạt)
- [ ] VNI (Samsung Keyboard, bố cục Qwerty VNI): `vie6t5 nam` ra `việt nam`, `d9u7o7n2g` ra `đường`
- [ ] Chọn một gợi ý thì gợi ý thay hẳn từ đang gõ (`teh` thành từ được chọn, không thành `teh` cộng thêm từ đó)
- [ ] Nhiều nhất chỉ chữ đầu của lệnh bị viết hoa (SwiftKey viết hoa chữ này)

### Trường hợp đặc biệt

- [ ] Cử chỉ vẫn chạy ở chế độ nhập IME
- [ ] Gõ bình thường không vô tình kích hoạt cử chỉ

---

## Thanh phím ảo

### Hàng dưới cùng

- [ ] Thanh phím hiện phía trên bàn phím hệ thống
- [ ] Nút bàn phím chạy đúng (hiện/ẩn bàn phím hệ thống)
- [ ] Nút IME chạy đúng (bật/tắt chế độ IME)
- [ ] Phím Esc gửi Escape (tắt Ctrl/Shift nếu đang bật)
- [ ] Phím bổ trợ Ctrl bật/tắt được (có dấu hiệu khi đang bật)
- [ ] Mũi tên Lên/Xuống chạy đúng
- [ ] Phím Enter gửi Enter
- [ ] Phím Tab gửi Tab
- [ ] ⋯ (Phím khác) ghim ở bên phải, ngoài phần cuộn
- [ ] Các nút dùng icon (cỡ dễ đọc, không phải ký hiệu)
- [ ] Nhấn giữ trên nút KHÔNG mở menu ngữ cảnh

### Các hàng mở rộng

- [ ] ⋯ hiện các hàng (Thao tác trên điện thoại, Chữ · Cuộn, Di chuyển) và ẩn chúng đi
- [ ] Nút lịch sử mở danh sách lịch sử lệnh và đóng các hàng mở rộng
- [ ] Chạm vào ô tìm lịch sử trên điện thoại: ô tìm vẫn hiện phía trên bàn phím
- [ ] Mở bàn phím ảo thì các hàng mở rộng đóng lại; ⋯ mở lại chúng khi bàn phím đang hiện
- [ ] Phím bổ trợ Shift bật/tắt được (có dấu hiệu khi đang bật); đóng các hàng thì Shift tắt
- [ ] ⇧Tab gửi Shift+Tab
- [ ] Mũi tên Trái/Phải chạy đúng
- [ ] Các phím Home, End, Delete, Backspace, Page Up/Down và Insert chạy đúng

### Tổ hợp Ctrl (nổi phía trên thanh phím)

- [ ] Ctrl+C (ngắt) chạy đúng
- [ ] Ctrl+D (EOF) chạy đúng
- [ ] Ctrl+Z (tạm dừng) chạy đúng
- [ ] Ctrl+L (xóa màn hình) chạy đúng
- [ ] Ctrl+A (đầu dòng) chạy đúng
- [ ] Ctrl+E (cuối dòng) chạy đúng
- [ ] Ctrl+B (lùi một ký tự) chạy đúng
- [ ] Ctrl+X (cắt) chạy đúng
- [ ] Ctrl+K (xóa tới cuối dòng) chạy đúng
- [ ] Ctrl+U (xóa tới đầu dòng) chạy đúng
- [ ] Ctrl+W (xóa một từ) chạy đúng
- [ ] Ctrl+R (tìm ngược) chạy đúng
- [ ] Ctrl+P (lệnh trước) chạy đúng
- [ ] Ctrl+N (lệnh sau) chạy đúng

### Tổ hợp Ctrl+Shift

- [ ] Ctrl+Shift+C khi đang chọn bằng chuột thì sao chép phần đó và không gửi gì (Chrome, Firefox, Edge trên Linux/Windows); không có phần chọn thì tổ hợp phím tới chương trình
- [ ] Cmd+C trên macOS sao chép phần chọn bằng chuột
- [ ] Ctrl+Shift+V (dán) chạy đúng
- [ ] Ctrl+Shift+Z (làm lại) chạy đúng
- [ ] Ctrl+Shift+X (cắt) chạy đúng

### Hàng Chữ · Cuộn (hàng mở rộng)

- [ ] Nút bật/tắt copy mode của tmux chạy đúng
- [ ] Phím Chọn chữ: nằm cạnh copy mode trên tmux, nằm thay chỗ đó trên Herdr
- [ ] Nút dán chạy đúng (từ nguồn đã cấu hình)
- [ ] Nút cuộn lên/xuống chạy đúng

### Cỡ chữ

- [ ] Chỉnh được cỡ chữ (từ 6 tới 24px)
- [ ] Cỡ chữ mặc định là 14px
- [ ] Cỡ chữ vẫn giữ sau khi tải lại

### Hỗ trợ IME

- [ ] Nhập tiếng Việt (IME) được trên điện thoại
- [ ] Cách gửi của IME theo đúng cài đặt (chỉ gửi / gửi + Enter)

---

## Thao tác nhanh (điện thoại)

- [ ] Không có phím ⚡ và không có bảng Quick actions; nút ⋯ (Phím khác) được ghim ở đầu bên phải thanh phím
- [ ] Chạm ⋯ trên điện thoại thì hiện hàng Thao tác (Xóa màn hình, Ngắt, Xóa dòng, Thoát) ở trên cùng các hàng mở rộng
- [ ] Thao tác Xóa màn hình (gửi 'clear' + Enter)
- [ ] Thao tác Ngắt (gửi Ctrl+C)
- [ ] Thao tác Xóa dòng (gửi Ctrl+U)
- [ ] Thao tác Thoát (gửi Ctrl+D)
- [ ] Có rung phản hồi khi thao tác
- [ ] Hàng dưới cùng ở 390px: ⌨, 文, Esc, Ctrl, ↑, ↓, Enter, Tab; hàng cuộn ngang được và ⋯ vẫn ở trên màn hình
- [ ] Mép của hàng dưới cùng còn che phím thì mờ dần; khi mọi phím vừa đủ thì không mờ
- [ ] Bật Ctrl (đang thu gọn hay mở rộng): các tổ hợp của nó nổi phía trên thanh phím, terminal giữ nguyên kích thước
- [ ] ⇧Tab trong hàng Di chuyển gửi Shift+Tab

---

## Đính kèm ảnh (terminal)

- [ ] Thanh phím có phím "Đính kèm ảnh" cạnh phím dán khi server nhận tải lên
- [ ] Ảnh PNG, JPEG, GIF hoặc WebP chọn từ phím đó được tải lên và đường dẫn trên máy host của nó (đặt trong ngoặc kép
      nếu có dấu cách) được gõ vào pane kèm một dấu cách ở cuối, không Enter
- [ ] Dán khi clipboard chỉ có ảnh (dán trong terminal, phím dán, nhấn giữ) cũng tải ảnh lên
      như vậy; clipboard có chữ thì dán chữ
- [ ] Trên 10 MiB: "Ảnh lớn hơn 10 MiB"; loại khác: "Chỉ đính kèm được ảnh PNG, JPEG, GIF và WebP";
      HEIC: "Không hỗ trợ ảnh HEIC. Hãy chia sẻ ảnh dưới dạng JPEG"
- [ ] Tải lên chậm thì hiện "Đang tải ảnh lên…"; chuyển pane trước khi tải xong thì hiện "Đã tải ảnh lên:
      <path>" kèm Chèn
- [ ] File nằm trong thư mục cache của người dùng (`~/.cache/termote/uploads` trên Linux) với tên ngẫu nhiên
- [ ] (Khi đã có vai trò chỉ xem, #236) thiết bị chỉ xem không có phím hay thao tác Đính kèm ảnh; chưa có vai trò đó
      thì chỉ unit test kiểm mục này

---

## Lịch sử lệnh

- [ ] Danh sách lịch sử mở từ nút trên thanh phím
- [ ] Tìm kiếm được (không phân biệt hoa thường)
- [ ] Điều hướng bằng bàn phím (mũi tên lên/xuống, Enter để chọn, Esc để đóng)
- [ ] Mục đang chọn được tô sáng và tự cuộn theo
- [ ] Xóa từng lệnh (icon thùng rác)
- [ ] Nút Xóa toàn bộ lịch sử
- [ ] Lưu tối đa 100 lệnh
- [ ] Lịch sử vẫn giữ sau khi tải lại

---

## Xác thực và chặn request

### Basic auth

- [ ] Lần đầu truy cập, trình duyệt hỏi thông tin đăng nhập
- [ ] Thông tin đúng thì vào được
- [ ] Thông tin sai bị từ chối (401)
- [ ] Đăng nhập vẫn giữ qua các lần tải lại trang (cookie phiên)
- [ ] Nhờ cookie phiên, điện thoại không hỏi đăng nhập hai lần
- [ ] Xóa cache và tải lại thì xóa cookie phiên (hỏi đăng nhập lại)
- [ ] Mật khẩu đã lưu là chuỗi rỗng thì xác thực vẫn bật: gặp cấu hình như vậy, `start` tạo và lưu mật khẩu mới

### Danh sách Host cho phép

- [ ] Request có header `Host` lạ nhận 403 (không tính Sec-Fetch)
- [ ] Loopback (`localhost`, `127.0.0.1`, `::1`) luôn được phép
- [ ] Địa chỉ nhận request tự có trong danh sách khi khởi động với `--lan`
- [ ] Tên Tailscale tự có trong danh sách khi khởi động với `--tailscale`
- [ ] Tên thêm bằng `--allow-host` được phép và vẫn giữ sau khi khởi động lại
- [ ] Không thể tắt phần kiểm tra này bằng `*` hay ký tự đại diện nào

### Chặn ghi / CSRF

- [ ] POST cross-site (`Sec-Fetch-Site: cross-site`) tới `/api/mux/*` bị từ chối
- [ ] POST `text/plain` tới `/api/mux/panes/{id}/keys` bị từ chối (415)
- [ ] `/api/mux/stream` từ chối Origin cross-site
- [ ] `/api/mux/stream` từ chối stream token thiếu, hết hạn hoặc đã dùng

### Chống dò mật khẩu

- [ ] Một IP nhập sai 5 lần trong một phút thì bị chặn (429)
- [ ] Một dải IPv6 /64 nhập sai 20 lần trong một phút thì bị chặn cả dải (429)
- [ ] Đằng sau `tailscale serve`, một người dùng Tailscale nhập sai 5 lần thì người dùng Tailscale khác vẫn đăng
      nhập được
- [ ] Log của server có `auth: failed login from <ip>` và `auth: <ip> blocked ...`, không có
      tên đăng nhập hay mật khẩu đã gửi
- [ ] Thời gian so sánh mật khẩu không phụ thuộc vào mật khẩu nhập vào

### Gia cố server

- [ ] Đã đặt ReadHeaderTimeout (chống Slowloris)
- [ ] Giới hạn kích thước body của request (8KB với các request ghi tới `/api/mux/*`)
- [ ] Lỗi nội bộ chỉ được ghi log phía server, client chỉ nhận thông báo chung
- [ ] `curl -sI -H 'Host: evil.example' http://127.0.0.1:7680/` (một phản hồi 403) và `curl -sI
      http://127.0.0.1:7680/` đều có `Cross-Origin-Opener-Policy: same-origin`,
      `Cross-Origin-Resource-Policy: same-origin` và `Permissions-Policy: camera=(), ...`; Bôi đen là sao
      chép và dán vẫn chạy

### Thiết bị đã ghép cặp

- [ ] `termote pair --expires 7d`: dòng in kèm mã ghi `valid for 7 days once used`; sau khi ghép cặp,
      `termote devices` hiện ngày ở cột VALID UNTIL và `the password (kept when a browser signs out)` ở cột PAIRED
      BY
- [ ] `termote pair` (không có `--expires`) và Cài đặt > Thiết bị & đăng nhập > Ghép thiết bị mặc định là 30 ngày;
      `--expires never` / **Không hết hạn** thì thiết bị ghép cặp không có thời hạn
- [ ] Ghép cặp một thiết bị chỉ xem có thời hạn, sửa `validUntil` của nó trong `devices.json` về quá khứ rồi khởi
      động lại server: thiết bị phải về `/login`, danh sách ghi "Đã hết hạn", log có đúng một dòng
      `audit: device-expired`
- [ ] Trên một thiết bị quyền đầy đủ đã ghép cặp, Ghép thiết bị chỉ cấp quyền chỉ xem (không có lựa chọn Quyền) và
      ghi `termote pair --role full`; thiết bị có thời hạn thì không có **Không hết hạn**
- [ ] Thu hồi một thiết bị quyền đầy đủ đã ghép cặp một thiết bị chỉ xem: hộp xác nhận ghi tên thiết bị chỉ xem và
      `termote start --fresh`; sau đó cả hai phải về `/login`, và `termote devices revoke` in `Also revoked`
- [ ] Đăng xuất trên một thiết bị quyền đầy đủ đã ghép cặp một thiết bị chỉ xem: thiết bị chỉ xem vẫn dùng được,
      danh sách ghi "Được ghép bởi một thiết bị đã bị xóa"
- [ ] `termote logs`: có dòng `audit:` cho mỗi mã, lần ghép cặp, lần thu hồi và lần đăng nhập bằng form, không có dòng nào cho
      các lần poll của `termote status`, và trong đó không có mã, token hay mật khẩu nào

### Người dùng cục bộ khác (native Linux/Windows)

- [ ] `termote start` in `Other local users allowed: none`
- [ ] Linux, một người dùng hệ điều hành thứ hai: `curl http://127.0.0.1:<port>/api/mux/health`, lệnh tương tự từ
      `--interface 127.0.0.2`, và (với `--lan`) tới IP LAN của máy đều thất bại (kết nối
      bị đóng, không có phản hồi HTTP); `termote logs` có đúng một dòng `audit: local-user-refused uid="<uid>"
      user="<name>"` và gợi ý `--allow-local-user` một lần
- [ ] Người dùng thứ hai gửi một request rồi đóng ngay (`printf 'GET / HTTP/1.0\r\n\r\n' | nc -q0 127.0.0.1 <port>`,
      lặp lại): lần nào cũng không có phản hồi
- [ ] `termote start --allow-local-user <second user>`: `curl` của người dùng đó giờ nhận 401; `start`
      liệt kê người đó; `--remove-local-user` từ chối lại; tên viết sai bị `start` từ chối
- [ ] Root (`sudo curl`), chính người dùng chạy server và máy khác trên LAN đều có phản hồi
- [ ] Proxy ngược (`nginx` chạy bằng `www-data`) bị từ chối; thêm `--allow-local-user www-data` thì qua được
- [ ] `tailscale serve` (Linux và Windows): URL Tailscale chạy mà không cần cho phép gì
- [ ] Windows, một người dùng thứ hai (`runas /user:other cmd`): `curl` tới `127.0.0.1` và `[::1]` bị từ chối,
      log ghi SID của người đó
- [ ] WSL 2 (mạng `NAT` và `mirrored`): trình duyệt trên Windows tới được server trong WSL
- [ ] macOS: `--allow-local-user` in ra rằng macOS không kiểm tra; log ghi `not checked on this OS`; không có gì bị
      từ chối
- [ ] Chế độ container và `termote-dev serve` khi chưa có cấu hình đã lưu: không có gì bị từ chối

### Trình duyệt đã đăng nhập

- [ ] Cài đặt > Thiết bị & đăng nhập liệt kê trình duyệt này ("Trình duyệt này"), cách nó đăng nhập, địa chỉ,
      trình duyệt và lần dùng gần nhất; `termote signins` liệt kê cùng các id đó
- [ ] Đăng xuất một trình duyệt khác từ Cài đặt: terminal đang mở của nó đóng lại, lần tải sau vào `/login`;
      `termote logs` có `audit: revoke-session ... via="settings"`
- [ ] Đăng xuất mọi trình duyệt khác vẫn giữ trình duyệt này; `termote signins revoke --all` đăng xuất mọi trình duyệt
- [ ] Đăng xuất "Trình duyệt này" thì đi tới `/login`
- [ ] Trên một thiết bị quyền đầy đủ đã ghép cặp, danh sách vẫn hiện nhưng không có nút Đăng xuất; thiết bị chỉ xem không có mục này
- [ ] Chạy đi chạy lại `curl -u admin:<pw> http://127.0.0.1:<port>/api/mux/health` thì danh sách không thêm dòng nào
- [ ] Khởi động lại server: mọi trình duyệt bị đăng xuất, thiết bị đã ghép cặp vẫn đăng nhập

### Socket cục bộ của CLI (native)

- [ ] `termote start`, rồi `termote status` ghi `Via: socket (no password sent)` và
      `termote status --json` có `"via": "socket"`; `~/.local/state/termote/run` là `drwx------`
      và `<port>.sock` là `srw-------` (Windows: không có file, mà là một named pipe)
- [ ] `termote update` (hoặc `update --version X.Y.Z --force`), rồi `termote status` vẫn ghi
      `Via: socket`, trên systemd (Linux), launchd (macOS) và Scheduled Task (Windows)
- [ ] `termote restart`, rồi `termote status` vẫn ghi `Via: socket`, trên cùng ba trình quản lý đó
- [ ] `termote stop`: file `.sock` biến mất; `kill -9` server thì file còn lại, và lần khởi động sau
      thay nó (lại là `Via: socket`)
- [ ] `termote pair`, `termote devices`, `termote signins` chạy được; `termote logs` có `ip="local"`
      và, với lần thu hồi, `by="password" via="cli"`
- [ ] Chế độ container: `termote container status` và `termote status` vẫn chạy (qua TCP)
- [ ] Hai người dùng hệ điều hành trên một máy: người thứ hai không mở được socket của người thứ nhất (Linux/macOS:
      `nc -U` / `curl --unix-socket` nhận `Permission denied`); `termote status` của chính người đó không ghi
      `Via: socket` cho server của người thứ nhất

### Link đăng nhập từ CLI

- [ ] `termote url --open` trong một trình duyệt chưa đăng nhập thì mở ứng dụng ở trạng thái đã đăng nhập, không
      hỏi mật khẩu; Cài đặt > Thiết bị & đăng nhập liệt kê nó là "Link từ CLI"
- [ ] `termote url --open --group <g> --tab <t>` mở đúng phiên đó (liên kết sâu vẫn giữ)
- [ ] Mở lại cùng file `~/.local/state/termote/run/login-*.html` (hoặc sau 30 s) thì hiện
      `This sign-in link has expired`, và đăng nhập bằng mật khẩu vẫn chạy ngay sau đó (không bị khóa)
- [ ] `ps`/Task Manager trong lúc mở: dòng lệnh của trình mở và của trình duyệt chỉ có đường dẫn file, không có
      token; `termote url --open` chỉ in ra link thường
- [ ] macOS (`open`), Windows (`rundll32`, với tên người dùng có dấu cách), WSL (`wslview`, trình
      duyệt trên Windows mở file), Linux (`xdg-open`)
- [ ] Firefox và Safari làm trình duyệt mặc định: vào thẳng ứng dụng, đã đăng nhập sẵn, không ghé qua trang đăng
      nhập
- [ ] Khi URL Tailscale là link chính: đăng nhập trên tên Tailscale
- [ ] File `.html` được đặt mở bằng trình soạn thảo: không đăng nhập được, `url --open` in
      `If no browser opened, open the link above`
- [ ] `termote url --copy` / `--qr` in link thường và không ghi file `login-*.html` nào

### Chế độ không xác thực

- [ ] Cờ `--no-auth` bỏ qua bước hỏi đăng nhập
- [ ] Truy cập thẳng mà không cần thông tin đăng nhập
- [ ] `--mux herdr --no-auth` bị từ chối nếu không kèm `--allow-herdr-no-auth`

---

## API endpoint

```bash
# Kiểm tra health
curl http://127.0.0.1:7680/api/mux/health

# Snapshot (group → tab → pane)
curl http://127.0.0.1:7680/api/mux/snapshot

# Tạo tab
curl -X POST http://127.0.0.1:7680/api/mux/tabs \
  -H 'Content-Type: application/json' \
  -d '{"groupId":"main","name":"test"}'

# Chọn tab
# Mọi request ghi đều cần Content-Type JSON, kể cả khi không có body (nếu không sẽ nhận 415)
curl -X POST http://127.0.0.1:7680/api/mux/tabs/<id>/select \
  -H 'Content-Type: application/json'

# Đổi tên tab
curl -X PATCH http://127.0.0.1:7680/api/mux/tabs/<id> \
  -H 'Content-Type: application/json' \
  -d '{"name":"newname"}'

# Đóng tab
curl -X DELETE http://127.0.0.1:7680/api/mux/tabs/<id> \
  -H 'Content-Type: application/json'

# Đóng một pane (chỉ Herdr)
curl -X DELETE http://127.0.0.1:7680/api/mux/panes/<id> \
  -H 'Content-Type: application/json'

# Gửi phím tới một pane
curl -X POST http://127.0.0.1:7680/api/mux/panes/<id>/keys \
  -H 'Content-Type: application/json' \
  -d '{"keys":"ls\n"}'

# Lấy token cho luồng terminal
curl http://127.0.0.1:7680/api/mux/stream-token
```

- [ ] Endpoint health trả 200 kèm `apiVersion`, `backend`, `version` và `install`
- [ ] Endpoint snapshot liệt kê group/tab/pane
- [ ] Tạo tab được
- [ ] Chọn tab được (tmux; Herdr trả 501 vì PWA tự chọn ở phía client)
- [ ] Đổi tên tab được
- [ ] Đóng tab được
- [ ] Gửi phím được
- [ ] Endpoint stream token trả token hợp lệ, dùng một lần (TTL 30 giây)
- [ ] Request không hợp lệ trả đúng lỗi (400/404/405/415)
- [ ] `/api/tmux/*` và `/terminal/` trả 404/410, không có phản hồi nào dùng được

---

## Đa nền tảng

### Linux

- [ ] Chế độ container chạy được
- [ ] Chế độ native chạy được (backend tmux và Herdr)
- [ ] CLI nhận đúng kiến trúc (x86_64/aarch64)

### macOS

- [ ] Chế độ container chạy được (Docker Desktop hoặc Podman)
- [ ] Chế độ native chạy được
- [ ] Biên dịch chéo được cho container Linux
- [ ] Nhận đúng IP LAN

### Windows

- [ ] Chế độ container chạy được (Docker Desktop)
- [ ] Chế độ native chạy được (psmux + Termote)
- [ ] Chỉ lưu hash argon2id của mật khẩu; cấu hình cũ dùng DPAPI vẫn đăng nhập được, sau đó được lưu lại bằng hash
- [ ] Link/Unlink tạo lệnh `termote` dùng được ở mọi nơi
- [ ] Các cờ của `termote` dùng cùng cú pháp Go như trên Unix (`--lan`, `--no-auth`, `--port`,
      `--tailscale`, `--fresh`, `--mux`, `--allow-host`, `--allow-herdr-no-auth`)

---

## Ứng dụng desktop

Chạy trên Windows (Termote native và Termote trong WSL), Linux (desktop có khay hệ thống và desktop không có) và macOS (chưa được
kiểm: issue #1143).

### Menu và truy cập web

- [ ] Để một agent dừng ở hộp thoại xin quyền: khoảng 15 giây sau, menu của biểu tượng khay có mục `Agent đang chờ (1)`, bên dưới là
      `<agent> · <workspace> / <tab> — cần bạn`. Bấm vào thì tới pane của agent, kể cả khi cửa sổ đang ẩn. Trên macOS và trên
      desktop không có khay, danh sách này nằm ở thanh menu
- [ ] macOS: biểu tượng trạng thái ở bên phải thanh menu nhìn rõ trên cả thanh menu sáng lẫn tối; bấm chuột trái hay chuột
      phải đều mở menu của nó, với các mục giống menu khay trên Windows; rê chuột lên thì hiện `Termote`, kèm số agent đang
      chờ khi có agent chờ
- [ ] macOS: đổi truy cập web, chế độ không cho máy ngủ và ngôn ngữ từ biểu tượng trạng thái, từ menu Termote hoặc từ Cài
      đặt: cả hai menu đều hiện đúng thay đổi. Khi ứng dụng khác đang ở phía trước, bấm Truy cập web trên biểu tượng trạng
      thái thì hộp thoại hỏi hiện lên trên cùng; bấm Hủy thì dấu chọn ở cả hai menu vẫn như cũ
- [ ] macOS: bấm Mở Termote trên biểu tượng trạng thái thì cửa sổ hiện ra, kể cả khi cửa sổ đã đóng, đã thu nhỏ hoặc ứng dụng
      bị ẩn bằng Cmd+H; biểu tượng Dock, số đếm trên đó, các menu Edit, View, Window và phím tắt của chúng vẫn hoạt động như trước
- [ ] Khi không agent nào chờ, menu ghi "Không có agent nào đang chờ". Agent trong workspace ẩn chỉ được tính vào số đếm
      (`1 agent trong workspace ẩn`). Tab tên `a & b_c` hiện trong menu đúng từng ký tự
- [ ] Tab chưa ai đặt tên, đang chạy Claude Code hoặc Codex: dòng trong menu và thông báo gọi tab theo tiêu đề cuộc trò
      chuyện, giống thanh tab. Ẩn workspace của tab thì thông báo ghi tên gốc của tab (chẳng hạn một con số), còn menu chỉ
      đếm chứ không ghi tên, kể cả với worktree của một checkout đã ẩn
- [ ] Linux, tab tên `Fix <b> & co`: thông báo có nút và thông báo không có nút (câu hỏi có bốn lựa chọn) đều hiện đúng tên
      như đã đặt
- [ ] Khi truy cập web đang bật, **Mở trong trình duyệt** mở địa chỉ dùng trên chính máy này. Mục **Sao chép …** ghi sẵn địa chỉ sẽ
      sao chép: ưu tiên Tailscale, Cloudflare rồi LAN, không có thì lấy địa chỉ trên máy này. Tắt truy cập web hoặc dừng server thì
      cả hai mục mờ đi, không bấm được
- [ ] Bật LAN, không dùng Tailscale hay Cloudflare, rồi chuyển máy sang mạng khác: trong vòng một phút, mục **Sao chép …** và
      **Sao chép liên kết** của trang dùng địa chỉ mới mà không cần khởi động lại ứng dụng hay server; khi máy không còn mạng
      nào thì cả hai dùng địa chỉ trên máy này
- [ ] Thử lại như trên khi Docker đang chạy (cả WSL dùng mạng mirrored): địa chỉ đưa ra không bao giờ là của mạng Docker
- [ ] Khi truy cập web đang bật, menu Tùy chọn khác của cửa sổ có mục **Sao chép liên kết**: liên kết gồm địa chỉ đó và pane đang
      xem (`…/#/s/…`, thêm `?machine=…` nếu đang mở một máy khác), mở được trên điện thoại. Tắt truy cập web thì mục này ẩn đi, bật
      lại thì hiện ra, không cần tải lại trang
- [ ] Tắt truy cập web, cho chương trình khác chiếm cổng rồi bật lại: hộp thoại nêu cả cổng cũ lẫn cổng mới, bật xong có thông báo
      địa chỉ mới

### Thông báo

- [ ] Khi đang dùng ứng dụng khác mà agent xin quyền, thông báo có nút **Cho phép lần này** và **Từ chối**; bấm nút nào thì agent nhận
      câu trả lời đó. Với câu hỏi có từ một đến ba lựa chọn, mỗi lựa chọn là một nút
- [ ] Thông báo không có nút khi câu hỏi có hơn ba lựa chọn, có nhiều bước, cho chọn nhiều mục, khi agent hỏi có tin cậy thư mục
      không, hoặc khi agent nằm trong workspace ẩn. Bấm vào thông báo thì tới pane
- [ ] Trả lời trong terminal trước, rồi mới bấm nút trên thông báo cũ: Termote báo câu hỏi đã đổi và không gõ gì vào pane
- [ ] Khi agent xong một lượt, trên Windows và macOS có thể nhắn tiếp cho agent ngay trong thông báo. Trên Linux, bấm **Trả lời** thì
      Chat mở ra, con trỏ nằm sẵn trong ô soạn tin
- [ ] Nhắn từ thông báo lúc ô nhập của agent còn bản nháp, hoặc nhắn một tin bắt đầu bằng `!`: Termote không gửi mà báo đã giữ lại tin.
      Mở Chat của agent đó thì thấy tin trong ô soạn tin
- [ ] Khi máy đang khóa màn hình, bấm nút hay nhắn từ thông báo đều không gửi gì tới agent

### Link và file

- [ ] Khởi động bằng `termote start --web=false`, rồi chạy `termote url --group <g> --tab <t>`: lệnh in ra link `termote://open?…`.
      Thêm `--open` thì tab đó mở trong ứng dụng; `--copy` và `--qr` cũng dùng được. Không nêu phiên nào thì lệnh từ chối
- [ ] Trong WSL, link có thêm `target=wsl:<distro>`; `termote status --json` có `"appLink": true`
- [ ] Bấm link `termote://` khi ứng dụng chưa mở, đang mở, và đang ẩn trong khay: lần nào cũng tới đúng pane. Link của một Termote
      khác thì ứng dụng hỏi trước khi chuyển sang; `termote://other` không mở pane nào
- [ ] tmux: nếu link trỏ tới pane ở window khác, ứng dụng hiện toast có nút **Mở**, bạn bấm thì mới chuyển
- [ ] Với bản zip hoặc AppImage, vào Cài đặt > Ứng dụng desktop > **Link termote://** để chọn bản này mở các link đó, bấm "Thôi mở bằng
      bản này" để bỏ. Với bản cài bằng bộ cài đặt, link mở được ngay mà không cần chọn
- [ ] Khi server chạy trên máy này, menu của file (trong cây thư mục và trên tab) có **Mở bằng ứng dụng mặc định** và **Hiện trong
      Finder** / **Explorer** / **thư mục**; mục thứ hai mở thư mục và chọn sẵn file đó. Trong trình duyệt, hoặc khi đang mở máy
      khác, menu không có hai mục này
- [ ] Mở một script hay một file chạy được: ứng dụng hỏi "Chạy file này như một chương trình?" và đặt sẵn lựa chọn ở Hủy
- [ ] Khi server chạy trong WSL, **Hiện trong Explorer** chọn đúng file, kể cả file có dấu cách trong tên

### Khởi động và phục hồi

- [ ] Chạy `wsl --shutdown` rồi mở ứng dụng để vào Termote trong WSL: trang "Đang khởi động Termote…" lần lượt đánh dấu xong WSL, server
      Termote và terminal, rồi vào ứng dụng. Nếu bấm một link `termote://` trong lúc chờ, vào xong ứng dụng tới luôn pane đó
- [ ] Khi server đang dừng, trang khởi động chuyển sang trang offline; bấm **Xem log của ứng dụng** ở đó thì đọc được log
- [ ] Buộc dừng tiến trình hiển thị trang (trên Windows là tiến trình renderer `msedgewebview2.exe` của ứng dụng): cửa sổ tự tải lại đúng
      trang đang xem. Trên macOS, nếu làm nhiều lần trong vài phút thì hiện "Termote ngừng phản hồi" và nút **Tải lại**
- [ ] Bật Cài đặt > Ứng dụng desktop > **Mở Termote khi đăng nhập** (lúc đầu tắt) rồi đăng nhập lại vào máy: Termote chạy ẩn trong khay,
      bấm biểu tượng thì cửa sổ hiện ngay. Nếu tắt mục này trong Task Manager, Cài đặt cho biết nó đang bị tắt ở đó, và **Mở cài đặt
      khởi động** đưa bạn tới đúng danh sách
- [ ] Ứng dụng tự mở lúc đăng nhập mà server chưa chạy: khi server chạy, ứng dụng tự vào Termote
- [ ] Đang mở ứng dụng, chạy `termote restart --port <n>`: các terminal tự kết nối lại, không phải tắt ứng dụng rồi mở lại

### Cỡ giao diện, mật khẩu và máy khác

- [ ] Nhấn `Ctrl +`, `Ctrl -` và `Ctrl 0` (macOS dùng Cmd): mọi cửa sổ cùng phóng to, thu nhỏ hoặc về cỡ gốc, trong khoảng 50% đến 200%.
      Mở lại ứng dụng thì cỡ vừa chọn vẫn còn. Cài đặt > Ứng dụng desktop > **Cỡ giao diện** ghi cỡ hiện tại và có nút Đặt lại
- [ ] Nhấn `F11` (macOS: `Ctrl+Cmd+F`) để cửa sổ đang dùng vào hoặc ra khỏi chế độ toàn màn hình
- [ ] Trong Cài đặt > Phím tắt, không gán được các phím trên cho lệnh khác
- [ ] Vào Cài đặt > Termote trên máy này > **Đặt mật khẩu mới**. Chọn **Tạo ngẫu nhiên** thì Termote không cho xem mật khẩu; chọn **Tự
      nhập** thì phải nhập hai lần giống nhau, ít nhất 8 ký tự. Termote khởi động lại xong, ứng dụng vẫn đăng nhập sẵn, còn trình
      duyệt phải đăng nhập lại
- [ ] Vào Cài đặt > Máy > Thêm máy: có gợi ý các `Host` trong `~/.ssh/config`. Chọn một tên thì tên đó chỉ được điền vào ô, phải bấm
      **Kết nối** mới bắt đầu kết nối. Máy nào đang ngoại tuyến thì có nút **Thử lại**
- [ ] Trên trình duyệt, Cài đặt > Máy chỉ liệt kê các máy kèm trạng thái và hướng dẫn thêm máy bằng ứng dụng desktop hoặc
      `termote machine add`. Máy đang ngoại tuyến có nút **Thử lại**, trừ trên thiết bị chỉ xem

### Log và chế độ gỡ lỗi

- [ ] Cài đặt > Ứng dụng desktop > **Log của ứng dụng desktop** cho đọc `desktop.log`, theo dõi dòng mới và lưu ra file. **Mở thư mục
      log**, ở đây hoặc trong menu, mở thư mục chứa file đó. Trong log không có URL, đường dẫn home hay tên pane
- [ ] Bật **Chế độ gỡ lỗi** (lúc đầu tắt, tự tắt sau 24 giờ) thì log ghi thêm mỗi lần bấm biểu tượng khay. Muốn bật cho riêng một lần
      chạy, mở ứng dụng với `--debug` hoặc `TERMOTE_DESKTOP_DEBUG=1`; Cài đặt cho biết chế độ này đang bật vì lý do đó
- [ ] Bấm `Ghi goroutine dump`, hoặc chạy `termote-desktop --dump` trong terminal: thư mục log có thêm file `goroutines-….txt`. Nếu ứng
      dụng không chạy, lệnh báo như vậy và thoát với mã 1
- [ ] Bật "Không cho máy ngủ khi agent đang làm việc" rồi giao việc cho agent: log có dòng `awake: holding`. Rút sạc khi chưa bật "Cả khi
      dùng pin" thì log có dòng `awake: let go`
- [ ] Bật Tự động và duyệt hai việc: giữa hai việc, log không có dòng `awake: let go` mà có `awake: holding (pending job, …)`. Agent chỉ
      còn một server chạy nền: 60 phút sau lần làm việc cuối, log có dòng `awake: let go (limit)`

## Cửa sổ của ứng dụng desktop

Chạy trên Windows, Linux (GNOME không có khay hệ thống, và một desktop có khay) và macOS (macOS chưa được kiểm: issue #1143).

- [ ] Một máy trên thanh bên mở một cửa sổ mới tới máy đó; cửa sổ chính giữ nguyên như cũ
- [ ] File trong File và diff trong Thay đổi mở một cửa sổ `solo`; "Mở trong cửa sổ chính" đưa cửa sổ chính
      tới đó và đóng cửa sổ này
- [ ] Tab/pane và màn hình tổng quan từ thanh tiêu đề, Mod+Enter trong Bảng lệnh; Shift+bấm mở một cửa sổ 1100×800
- [ ] Cửa sổ thứ 9 hiện toast "Đang mở quá nhiều cửa sổ"; nhấp đúp vào "Mở trong cửa sổ mới" chỉ mở một cửa sổ
      và không có toast
- [ ] Cửa sổ cho server này và cho một máy khác đều mở được; diff của một file đổi tên nằm dưới đường dẫn
      tiếng Việt sâu nhiều cấp mở được trong một cửa sổ
- [ ] Terminal trong cửa sổ thứ hai gõ và nhận được; terminal của cửa sổ chính vẫn chạy
- [ ] DevTools (`make build-desktop`; gói phát hành không có DevTools) trong cửa sổ thứ hai: `window.__termoteDesktopToken` không còn khi trang đã lấy nó,
      `window.open('/')` trả `null`, `getUserMedia({video:true})` bị từ chối
- [ ] Lưu file từ cửa sổ thứ hai: hộp thoại nằm trên cửa sổ đó
- [ ] Đổi đích kết nối (Windows có WSL): các cửa sổ khác đóng trước khi cửa sổ chính tải đích mới
- [ ] Dừng server, rồi Tải lại trong cửa sổ chính: cửa sổ hiện trang offline, các cửa sổ khác đóng, tiêu đề
      trở về mặc định; khởi động server, "Thử lại": "Mở trong cửa sổ mới" chạy được ngay
- [ ] Đóng cửa sổ chính khi còn cửa sổ khác đang mở thì thoát ứng dụng
- [ ] Có thông báo khi cửa sổ thứ hai đang focus: không có thông báo của hệ điều hành (trang hiện banner của nó);
      bấm vào một thông báo khi ứng dụng đang ở phía sau thì đưa cửa sổ chính lên trước
- [ ] Tải lại trong cửa sổ thứ hai chỉ tải lại cửa sổ đó, ở chế độ khay và chế độ thanh menu; Tải lại trong cửa sổ
      chính đưa nó về `/`
- [ ] "Mở trong cửa sổ chính" từ cửa sổ thứ hai đang focus, rồi chuyển sang ứng dụng khác: thông báo của hệ điều hành hiện ra
- [ ] Tiêu đề: đổi tab hoặc mở file thì tiêu đề của cửa sổ đó đổi trong vòng một giây (thanh tiêu đề, thanh tác vụ hoặc
      Dock); có `●` khi một agent đang chờ; có nhãn của đích ở cuối khi có hai đích
- [ ] Tiêu đề pane có ký tự điều khiển chiều chữ (`printf '\033]2;A\u202eB\a'`): tiêu đề cửa sổ không còn ký tự đó
- [ ] Tiêu đề pane 200 ký tự gồm `U+2800` và chữ cái: tiêu đề cửa sổ vẫn kết thúc bằng `— Termote`; phiên bản
      server chỉ nằm trong menu
- [ ] Gói phát hành (`scripts/package-desktop.sh`) không mở được công cụ soi trang: trên macOS, menu Develop của
      Safari không liệt kê nó dưới máy Mac này (bản build bằng `make build-desktop` thì có, tên là
      `termote-desktop`); trên Windows F12 và mục Inspect của menu ngữ cảnh không làm gì; trên Linux menu ngữ cảnh
      không có Inspect Element
- [ ] DevTools (`make build-desktop`): `Window.SetTitle('x')`, `Window.Close()`, `Window.Hide()` của `@wailsio/runtime` bị từ chối ở
      mọi cửa sổ; sao chép và dán hơn 512 KB vẫn được; "Open link" vẫn mở trình duyệt của hệ thống

## Trình cài đặt ứng dụng desktop

CI cài bản setup Windows và các gói Linux (`desktop-installer-windows`, `desktop-packages-linux`);
các mục dưới đây cần người kiểm trên hệ thống thật.

- [ ] macOS: mở DMG, khởi động Termote từ cửa sổ của nó: Cài đặt > Giới thiệu nhắc kéo ứng dụng vào Applications
- [ ] macOS, tài khoản quản trị: kéo vào `/Applications`, mở, tự cập nhật từ một bản phát hành cũ hơn được
- [ ] macOS, tài khoản thường (không phải quản trị): kéo vào `~/Applications`, mở, tự cập nhật được
- [ ] Windows (amd64; cả arm64 khi có máy): cài không cần quyền quản trị, khởi động từ menu Start,
      bản setup và các trang của nó hiện tiếng Việt trên Windows tiếng Việt
- [ ] Windows: ứng dụng đã cài tự cập nhật từ một bản phát hành cũ hơn; trang `Installed apps` hiện phiên bản mới
- [ ] Windows: chạy bản setup mới hơn khi ứng dụng đang chạy thì bị từ chối; thoát ứng dụng rồi thì bản setup nâng cấp và giữ lựa chọn
      lối tắt trên Desktop
- [ ] Windows: đang chạy một bản không cần cài (file exe trong zip) thì không gỡ cài đặt được; thoát bản đó rồi gỡ
      mà không tích ô thì bản không cần cài vẫn giữ đăng nhập, tích ô thì lần khởi động sau phải ghép cặp lại
- [ ] Linux (Ubuntu 24.04): `sudo apt install ./<deb>`, khởi động từ menu ứng dụng (có icon),
      Cài đặt > Giới thiệu ghi tên gói cần tải; `sudo apt remove termote-desktop` không để lại file nào
- [ ] Ứng dụng cũ hơn bản phát hành mới nhất, server chạy từ mã nguồn: hộp thoại chỉ có "Chỉ ứng dụng", lên bản mới
      nhất, và báo server vẫn ở phiên bản hiện tại; ứng dụng mở lại ở phiên bản đó và vẫn dùng được với server
      chạy từ mã nguồn (hoặc hiện trang hướng dẫn cập nhật Termote)
- [ ] Server đã cài, cũ hơn bản phát hành mới nhất: hộp thoại có "Cập nhật server và ứng dụng" và "Chỉ ứng dụng";
      chọn "Chỉ ứng dụng" thì ứng dụng mới hơn server, và Cài đặt > Giới thiệu báo ứng dụng mới hơn Termote
- [ ] Server chạy từ mã nguồn: không hộp thoại nào đề nghị cập nhật server (`termote update` từ chối trường hợp này)
- [ ] Cài đặt > Giới thiệu > Cập nhật Termote trong ứng dụng: không mở tab nào, Cài đặt đóng lại, thanh ở thanh bên
      hiện "Đang cập nhật server", kèm phần trăm tăng dần khi server đang tải gói cập nhật và chỉ nhấp nháy ở các
      bước còn lại, rồi "Đang tải v…" với phần trăm tăng dần, rồi "Bản v… đã sẵn sàng" kèm nút Khởi động
      lại; bấm vào thì bản mới mở ra; terminal vẫn dùng được suốt quá trình đó
- [ ] Làm lại trong cửa sổ hẹp và trong cửa sổ tập trung: thanh thành một biểu tượng trên thanh tiêu đề, bấm vào để
      mở
- [ ] Bấm ✕ khi đang tải: hiện "Đang hủy…", rồi thanh biến mất, cạnh ứng dụng không còn thư mục
      `.termote-desktop-update-*` nào; bấm Cập nhật Termote lại thì tải từ đầu
- [ ] Đã sẵn sàng, thoát ứng dụng thay vì Khởi động lại: lần mở sau chạy bản mới, và `<it>.old` mất đi ở lần mở
      kế tiếp
- [ ] Đã sẵn sàng, bấm ✕ (ẩn), rồi bấm Cập nhật Termote lại: thanh đã sẵn sàng hiện lại, không tải lại gì
- [ ] Đã sẵn sàng, rồi mở thêm một bản ứng dụng khác: bấm Khởi động lại không có tác dụng, thanh vẫn ở trạng thái
      sẵn sàng và nhắc đóng bản kia trước; đóng xong bấm Khởi động lại thì bản mới mở ra, không phải tải lại
- [ ] Đã sẵn sàng, Khởi động lại bị bản kia chặn, rồi thoát cả hai: lần mở sau chạy bản mới
- [ ] Cập nhật lên một bản đổi API: sau khi server khởi động lại, cửa sổ hiện `/desktop/update` (không hiện trang
      ứng dụng cũ) với tiến trình và nút Khởi động lại
- [ ] Windows: đã sẵn sàng, rồi đăng xuất khỏi Windows: lần mở sau vẫn chạy bản cũ, không còn sót file đánh dấu nào
- [ ] Làm lại với server nằm trong WSL và trên Windows: phần trăm vẫn hiện, và Chi tiết không bao giờ hiện dòng
      `::termote-progress::`
- [ ] Server quá cũ, chưa báo được tiến độ tải, hoặc cài bằng Homebrew: thanh chỉ nhấp nháy và cập nhật vẫn xong
- [ ] Cập nhật server thất bại: thanh báo cập nhật không hoàn tất, Chi tiết mở `/desktop/update` kèm những gì lệnh đã in ra
- [ ] Mở một bản ứng dụng cũ hơn bản phát hành mới nhất: ứng dụng lặng lẽ tải bản mới, không hỏi gì, tải xong thì thanh cập nhật có nút
      Khởi động lại. Server không bị cập nhật theo
- [ ] Bấm ✕ khi ứng dụng đang tự tải: ứng dụng bỏ qua phiên bản này, lần mở sau cũng không tải. Bấm ✕ khi đã tải xong: thanh ẩn đi cho tới
      lần mở sau, và nếu thoát ứng dụng lúc đó thì bản mới không được cài
- [ ] Tắt Cài đặt > Ứng dụng desktop > **Tự tải bản cập nhật**: ứng dụng không tải gì cho tới khi bạn bấm Cập nhật Termote

---

## Build và CI/CD

```bash
make build
make test
```

- [ ] PWA build không lỗi: `pnpm --filter termote build`
- [ ] TypeScript biên dịch không lỗi: `pnpm --filter termote exec tsc --noEmit`
- [ ] Lint qua: `pnpm --filter termote lint:ci`
- [ ] Go build không lỗi: `cd server && go build .`
- [ ] Test Go qua trên Linux, macOS và Windows: `cd server && go test ./...`
- [ ] Mọi test shell đều qua: `make test`
- [ ] Push lên thì CI của website chạy
- [ ] Website triển khai thành công

---

## Unit test

```bash
pnpm --filter termote test
```

- [ ] Mọi unit test Vitest đều qua (hooks, utils, contexts)

## E2E test

Chạy trên một server dùng một lần, không có cấu hình đã lưu, khởi động với cùng `TERMOTE_PASS` (hoặc
`TERMOTE_NO_AUTH=true`). Termote chỉ giữ hash của mật khẩu đã lưu nên không có cách nào đọc lại mật khẩu đó.

```bash
TERMOTE_PASS=<pw> pnpm --filter termote test:e2e
```

- [ ] Mọi test Playwright đều qua
- [ ] Test chạy được mà không mở cửa sổ trình duyệt (`headless`)
- [ ] Test chạy được với cờ `--ui`

---

## Ghi chú

_Ghi lại mọi lỗi hoặc điều quan sát được trong lúc test:_

-

---

**Người test:** **\*\***\_\_\_**\*\***

**Ngày:** **\*\***\_\_\_**\*\***

**Phiên bản:** **\*\***\_\_\_**\*\***
