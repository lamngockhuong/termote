import type en from '../en/errors'
import type { Translation } from '../types'

export default {
  'errors.held_same_dialog':
    'Đã gửi câu trả lời. Một hộp thoại giống hệt đang hiện: có thể là tin thứ hai, hoặc tin đầu chưa đóng. Hãy xem lại trước khi trả lời tiếp.',
  'errors.unknown': 'Server không hoàn tất được yêu cầu. Hãy thử lại',
  'errors.agent_blocked': 'Agent đang chờ trả lời một hộp thoại',
  'errors.agent_no_turn':
    'Màn hình của agent không có dòng báo đang làm: có thể agent chỉ đang chờ việc chạy nền, hoặc bản Claude Code này hiển thị dòng đó khác. Hãy xem pane',
  'errors.agent_not_working': 'Agent đang không làm gì nên không có gì để dừng',
  'errors.agent_unavailable': 'Dịch vụ của agent không trả lời. Hãy thử lại',
  'errors.ambiguous': 'Có hơn một worktree dùng nhánh này',
  'errors.answer_always_refused':
    'Chỉ bạn mới được chọn câu trả lời luôn cho phép, hoặc chuyển tin đang bị giữ, và phải chọn ngay trong hộp thoại',
  'errors.answer_dialog_cut':
    'Termote không thấy hết hộp thoại nên không cho chấp nhận từ dòng lệnh: hãy trả lời trong terminal',
  'errors.answer_not_allowed':
    'Câu trả lời này không gửi được từ thông báo: hãy trả lời trong pane',
  'errors.answer_not_confirmed': 'Đã gửi câu trả lời nhưng hộp thoại vẫn mở',
  'errors.agents_moving':
    'Agent này đang được chuyển sang backend terminal khác. Hãy thử lại sau giây lát',
  'errors.not_switching': 'Không có lệnh termote backend switch nào đang chạy',
  'errors.ask_browser_only':
    'Trên một Termote khác, câu hỏi chỉ được trả lời hay bỏ qua từ trình duyệt, không bao giờ từ dòng lệnh của nó',
  'errors.ask_busy': 'Đang gửi một câu trả lời cho câu hỏi này. Hãy thử lại',
  'errors.ask_closed': 'Câu hỏi này đã được trả lời hoặc bị bỏ qua',
  'errors.ask_conflict': 'Câu hỏi này vừa được thay đổi ở nơi khác',
  'errors.ask_invalid': 'Câu hỏi này không nhận câu trả lời đó',
  'errors.ask_no_agent':
    'Orchestrator đặt câu hỏi này không còn chạy nữa. Hãy trả lời trong terminal của nó',
  'errors.ask_not_found': 'Câu hỏi này không còn tồn tại',
  'errors.review_ask_user_only':
    'Chỉ bạn mới trả lời được yêu cầu duyệt, từ trình duyệt đã đăng nhập',
  'errors.review_files_changed':
    'Các file cần duyệt đã đổi từ khi agent hỏi: hãy đọc lại',
  'errors.review_file_invalid':
    'Không duyệt được file này: đây không phải file thường trong worktree của việc, hoặc là file bí mật',
  'errors.review_no_worktree': 'Việc này không có worktree để duyệt file',
  'errors.base_not_found': 'Nhánh gốc không trỏ tới commit nào',
  'errors.base_required': 'Hãy chọn nhánh gốc: đây là worktree chính',
  'errors.branch_exists':
    'Nhánh đã tồn tại nên được checkout, bỏ qua nhánh gốc',
  'errors.branch_clash':
    'Tên một nhánh khác trùng với một thư mục trong tên nhánh này, hoặc ngược lại (không thể có cùng lúc test và test/x). Hãy chọn tên khác',
  'errors.busy': 'Một thay đổi khác vẫn đang chạy. Hãy thử lại',
  'errors.changed': 'Đã thay đổi từ lúc đọc. Hãy xem lại',
  'errors.ci_busy':
    'Đang gửi quá nhiều yêu cầu tới GitHub. Hãy thử lại sau một phút',
  'errors.ci_failed': 'gh trên server không đọc được các pull request',
  'errors.ci_gh_auth':
    'gh trên server chưa đăng nhập: hãy chạy gh auth login ở đó',
  'errors.ci_gh_missing': 'Server chưa cài gh (GitHub CLI)',
  'errors.ci_no_repo':
    'Nhánh của việc không nằm trên repo GitHub nào mà gh đã đăng nhập',
  'errors.ci_nothing_failed': 'Không pull request nào có check không đạt',
  'errors.ci_unavailable': 'Server này không theo dõi pull request',
  'errors.cli_only': 'Việc này chỉ làm được bằng lệnh termote trên máy đó',
  'errors.conflict': 'Đã bị sửa ở nơi khác',
  'errors.create_failed': 'Git không tạo được worktree',
  'errors.creator_gone': 'Mã này không còn dùng được',
  'errors.cross_device': 'Chỗ mới nằm trên một hệ thống file khác',
  'errors.default_session': 'Không đổi tên được phiên mặc định',
  'errors.delegation_out_of_scope':
    'Không có ủy quyền nào áp dụng cho hộp thoại này. Hãy tự trả lời',
  'errors.delivered_not_submitted':
    'Chữ đã nằm trong ô nhập nhưng chưa được gửi',
  'errors.desktop_feed_busy':
    'Có quá nhiều ứng dụng desktop đang theo dõi server này',
  'errors.devices_not_revoked':
    'Đã đăng xuất, nhưng các thiết bị nó đã ghép vẫn còn',
  'errors.dirty': 'Worktree còn thay đổi chưa commit hoặc chưa theo dõi',
  'errors.draft_changed':
    'Ô nhập trong terminal đã thay đổi từ lúc đó; chưa gửi gì cả',
  'errors.draft_cli_refused':
    'CLI không bao giờ gửi nội dung người dùng đang gõ dở',
  'errors.draft_not_submitted':
    'Đã nhấn Enter nhưng bản nháp vẫn nằm trong ô nhập. Hãy xem terminal',
  'errors.duplicate_name': 'Có hai mục trùng tên',
  'errors.empty_match': 'Mẫu tìm khớp cả chuỗi rỗng',
  'errors.encrypted': 'File được bảo vệ bằng mật khẩu',
  'errors.exists': 'Tên này đã được dùng',
  'errors.file_changed': 'File đã đổi từ lúc đọc',
  'errors.filtered': 'File được git xử lý qua filter. Hãy dùng terminal',
  'errors.finish_agent_background':
    'Agent vẫn còn việc chạy nền. Hãy chờ nó xong',
  'errors.backend_changed':
    'Termote đã chuyển sang backend terminal khác. Hãy thử lại',
  'errors.finish_agent_elsewhere':
    'Agent của việc này nằm trong backend terminal mà Termote dùng trước đây nên Termote không thấy được. Hãy quay lại backend đó trước',
  'errors.finish_agent_left':
    'Agent đã thoát trong lúc bạn đang xem. Hãy xem lại việc này rồi thử lại',
  'errors.finish_agent_changed': 'Pane của việc này giờ chạy một agent khác',
  'errors.finish_agent_working': 'Agent đang làm. Hãy chờ nó dừng',
  'errors.finish_env_changed':
    'Các tab, file .env hoặc repo git cần xác nhận đã thay đổi. Hãy xem lại',
  'errors.finish_env_none':
    'Không còn lượt dọn dẹp nào chờ xác nhận này. Hãy dọn lại, hoặc nhờ orchestrator chạy lại',
  'errors.finish_env_pwa_only':
    'Chỉ bạn mới xác nhận được thao tác này, từ ứng dụng đã đăng nhập bằng mật khẩu hoặc thiết bị đã ghép',
  'errors.finish_failed': 'Không dọn được việc này',
  'errors.finish_git_timeout':
    'git đọc worktree quá lâu. Hãy chờ nửa phút rồi thử lại',
  'errors.finish_job_active':
    'Chỉ dọn được việc đang chờ xem lại hoặc đã kết thúc',
  'errors.finish_needs_close':
    'Tab của việc này nằm trong worktree. Hãy đóng cả tab',
  'errors.finish_needs_remove':
    'Đây là tab cuối của workspace chứa worktree. Hãy xóa cả worktree',
  'errors.finish_no_worktree': 'Việc này không có worktree',
  'errors.finish_not_mine': 'Chỉ agent đã giao việc này mới dọn được nó ở đây',
  'errors.finish_from_job_agent':
    'Agent của việc do Termote tự khởi động không được dọn việc do lịch hay trigger tạo ra',
  'errors.finish_new_turn':
    'Agent vừa trả lời thêm trong lúc bạn đang xem. Hãy đọc câu trả lời cuối rồi thử lại',
  'errors.finish_other_job':
    'Một việc khác đang dùng agent của việc này, hoặc worktree có thể là của việc khác',
  'errors.finish_user_pwa_only':
    'Chỉ bạn mới dọn được việc theo cách này, từ ứng dụng đã đăng nhập bằng mật khẩu hoặc thiết bị đã ghép',
  'errors.finish_open_ask': 'Vẫn còn một câu hỏi về việc này đang chờ trả lời',
  'errors.finish_self':
    'Tab hoặc worktree của việc này chứa chính agent đang dọn nó',
  'errors.finish_self_unknown':
    'Termote không biết lệnh này chạy trong pane nào. Hãy dọn dẹp từ ứng dụng',
  'errors.finish_tab_busy':
    'Một tab cần đóng đang chạy chương trình, hoặc có thể có lệnh gõ dở ở dấu nhắc',
  'errors.finish_tabs_changed':
    'Workspace của worktree có các tab khác với những tab bạn đã đồng ý đóng',
  'errors.finish_tabs_open':
    'Workspace của worktree còn tab khác. Hãy xác nhận đóng chúng',
  'errors.finish_unread': 'Câu trả lời cuối của agent chưa được đọc',
  'errors.finish_worktree_env':
    'Worktree có file .env hoặc repo git riêng mà git bỏ qua; xóa worktree sẽ xóa luôn chúng',
  'errors.finish_worktree_not_made':
    'Worktree đã có từ trước khi giao việc. Hãy xóa nó trong danh sách worktree',
  'errors.finish_worktree_shared':
    'Một workspace hoặc tab khác đang dùng worktree này',
  'errors.finish_worktree_unreadable':
    'Trong worktree có thư mục mà git không đọc được, nên Termote chưa đóng hay xóa gì. Hãy sửa quyền của thư mục đó hoặc tự xóa nó, rồi thử lại',
  'errors.folder_reaches':
    'Thư mục chứa, hoặc nằm cạnh, liên kết có thể dẫn Windows sang máy khác. Hãy mở trực tiếp từ Windows',
  'errors.full_needs_password':
    'Chỉ làm được khi đăng nhập bằng mật khẩu hoặc dùng CLI',
  'errors.grant_invalid': 'Không thể ủy quyền cho tiền tố lệnh này',
  'errors.job_not_mine': 'Việc này không do Termote này tạo hay khởi động',
  'errors.own_layout_unknown':
    'Bố cục đã lưu là của một phiên bản Termote khác nên không đổi được ở đây',
  'errors.review_nothing_new':
    'Chưa pull request nào của việc này có review để gửi',
  'errors.grant_not_found': 'Ủy quyền này không còn tồn tại',
  'errors.grant_outside_worktree':
    'Agent của việc này đang làm ở ngoài worktree của việc, nên không cấp được ủy quyền sửa file',
  'errors.grant_pwa_only':
    'Chỉ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị ghép cặp toàn quyền mới cấp được ủy quyền',
  'errors.hardlink': 'File có nhiều liên kết cứng',
  'errors.has_worktrees': 'Workspace này có worktree liên kết',
  'errors.hc_config_browser_only':
    'Thiết lập của herdr-core chỉ đổi được từ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp',
  'errors.hc_config_changed':
    'config.toml của herdr-core vừa bị sửa, hoặc dòng này không đổi an toàn được. Hãy tự sửa file',
  'errors.hc_config_unreadable':
    'Không đọc được config.toml của herdr-core. Hãy sửa file trước',
  'errors.hc_config_unsupported':
    'Cần herdr-core 0.1.23 trở lên, chạy cùng thiết lập với Termote',
  'errors.head_moved': 'HEAD đã đổi từ lúc đọc',
  'errors.hunk_unsupported': 'Không áp dụng được thay đổi này theo từng hunk',
  'errors.import_changed': 'Đã thay đổi từ lúc xem trước',
  'errors.in_use': 'File đang mở trong một chương trình khác',
  'errors.index_locked': 'Một lệnh git khác đang giữ khóa index',
  'errors.input_has_draft':
    'Ô nhập trong terminal đang có chữ; hãy gửi hoặc xóa nó trong terminal',
  'errors.input_busy':
    'Một tin nhắn trước đó tới pane này vẫn đang được gửi. Hãy thử lại',
  'errors.input_not_ready': 'Lúc này agent chưa nhận được nội dung nhập',
  'errors.interrupt_pending': 'Agent vừa được dừng',
  'errors.invalid_action': 'Không rõ thao tác này',
  'errors.invalid_after': 'Vị trí yêu cầu không hợp lệ',
  'errors.invalid_amount': 'Mức thay đổi nằm ngoài giới hạn',
  'errors.invalid_base': 'Tên nhánh gốc không hợp lệ',
  'errors.invalid_choice': 'Đó không phải một lựa chọn có sẵn',
  'errors.invalid_cwd':
    'Thư mục phải là đường dẫn tuyệt đối hoặc ~/… trên máy host',
  'errors.invalid_direction': 'Hướng không hợp lệ',
  'errors.invalid_done_mode':
    'Lựa chọn thông báo khi agent xong lượt không hợp lệ',
  'errors.invalid_endpoint': 'Địa chỉ nhận thông báo không hợp lệ',
  'errors.invalid_exclude': 'Có một tên loại trừ không hợp lệ',
  'errors.invalid_glob': 'Mẫu tên file không hợp lệ',
  'errors.invalid_group_id': 'Nhóm không hợp lệ',
  'errors.invalid_index': 'Danh sách có thể đã đổi. Hãy xem lại',
  'errors.invalid_keys': 'Khóa nhận thông báo không hợp lệ',
  'errors.invalid_kind': 'Không rõ agent này',
  'errors.invalid_lines': 'Số dòng nằm ngoài giới hạn',
  'errors.invalid_mode': 'Chế độ không hợp lệ',
  'errors.invalid_name': 'Tên không hợp lệ',
  'errors.invalid_path': 'Đường dẫn không hợp lệ',
  'errors.invalid_regex': 'Biểu thức chính quy không hợp lệ',
  'errors.invalid_request': 'Server không dùng được yêu cầu này',
  'errors.invalid_role': 'Mức quyền không hợp lệ',
  'errors.invalid_root': 'Không chạy tác vụ được trong thư mục của pane',
  'errors.invalid_settings': 'Cài đặt được đề xuất không hợp lệ',
  'errors.invalid_tab_id': 'Tab không hợp lệ',
  'errors.invalid_task': 'Tác vụ không hợp lệ. Hãy sửa nó trong Cài đặt',
  'errors.invalid_template': 'Mẫu không hợp lệ',
  'errors.invalid_text': 'Chữ đang trống hoặc có ký tự điều khiển',
  'errors.invalid_validity': 'Thời hạn không hợp lệ',
  'errors.invalid_worktree_setup':
    'Có mục trong thiết lập worktree không lưu được',
  'errors.issue_bad_query':
    'Chỉ tìm bằng chữ cái, chữ số, dấu cách, dấu chấm, gạch ngang hoặc gạch dưới',
  'errors.issue_is_pr': 'Số này là một pull request, không phải issue',
  'errors.issue_not_found':
    'Repo của workspace không có issue này, hoặc gh không tìm thấy',
  'errors.job_after_missing': 'Một việc mà việc này chờ không còn tồn tại',
  'errors.job_conflict': 'Việc này vừa được thay đổi ở nơi khác',
  'errors.job_cycle': 'Các việc này sẽ chờ lẫn nhau',
  'errors.job_invalid': 'Việc này không nhận thay đổi đó',
  'errors.job_issue_bound':
    'Việc này đã có agent hoặc worktree nên không đổi issue được nữa',
  'errors.job_no_agent': 'Không có agent nào chạy trong pane đó',
  'errors.job_not_found': 'Việc này không còn tồn tại',
  'errors.job_open_ask':
    'Việc này đang chờ bạn trả lời một câu hỏi. Hãy trả lời hoặc bỏ qua câu hỏi đó trước',
  'errors.job_not_todo': 'Việc này đã được bắt đầu rồi',
  'errors.job_unfinished': 'Chỉ xóa được việc đã xong, thất bại hoặc bị bỏ',
  'errors.job_workspace_bound':
    'Việc này đã có agent hoặc worktree nên không đổi được workspace',
  'errors.job_workspace_unknown': 'Không có workspace nào như vậy đang mở',
  'errors.jobs_full': 'Kế hoạch đã đầy. Hãy xóa bớt các việc đã xong trước',
  'errors.jobs_unavailable': 'Server này không hỗ trợ kế hoạch',
  'errors.last_pane': 'Muốn đóng pane cuối cùng của tab thì hãy đóng tab',
  'errors.layout_busy': 'Bố cục vừa thay đổi. Hãy thử lại',
  'errors.layout_source_changed': 'Nguồn bố cục vừa đổi. Hãy tải lại trang',
  'errors.lfs_pointer': 'File là một con trỏ Git LFS',
  'errors.linked_source': 'Workspace nguồn là một worktree liên kết',
  'errors.linked_worktree':
    'Worktree liên kết di chuyển cùng workspace của repository',
  'errors.machine_disabled':
    'Máy này đang bị vô hiệu hóa. Bật lại bằng: termote machine enable <id|label>',
  'errors.machine_forbidden':
    'Thao tác này không dùng được qua một Termote khác',
  'errors.machine_incompatible':
    'Máy này chạy bản Termote khác. Hãy cập nhật cả hai lên cùng một bản',
  'errors.machine_maybe_sent':
    'Máy này không phản hồi, nhưng thay đổi có thể đã được áp dụng. Hãy kiểm tra trước khi thử lại',
  'errors.machine_offline':
    'Máy này không phản hồi. Kiểm tra bằng: termote machine status',
  'errors.machine_route_forbidden': 'Không dùng được trên máy khác',
  'errors.machine_unauthorized':
    'Máy này từ chối kết nối. Kiểm tra bằng: termote machine status',
  'errors.machine_unknown': 'Máy này đã bị gỡ',
  'errors.machines_unreadable': 'Không đọc được file danh sách máy',
  'errors.name_taken': 'Tên này đã được dùng',
  'errors.newer_format':
    'Mục này được lưu bằng bản Termote mới hơn. Hãy cập nhật Termote để sửa nó',
  'errors.no_client':
    'Hãy mở phiên Zellij này trong một terminal (hoặc trong Termote) trước khi thêm tab',
  'errors.no_layout': 'Hãy mở herdr-app trên máy này trước',
  'errors.no_merge_base': 'Nhánh này không có lịch sử chung với nhánh gốc',
  'errors.no_neighbor': 'Phía đó không có pane nào',
  'errors.no_room': 'Không còn chỗ cho pane mới',
  'errors.no_start': 'Chưa có agent nào được khởi động trong pane này',
  'errors.no_version': 'Phiên bản này của file không còn nữa',
  'errors.not_allowed': 'Vị trí này không được phép',
  'errors.not_changed': 'Không có gì thay đổi',
  'errors.not_directory': 'Một phần của đường dẫn không phải thư mục',
  'errors.not_document': 'Không phải file PDF, .xlsx hay .docx',
  'errors.not_html': 'Không phải file .html hay .htm',
  'errors.not_editable': 'Không sửa được file này ở đây',
  'errors.not_empty': 'Thư mục không trống',
  'errors.not_file': 'Không phải file thường',
  'errors.not_found': 'Mục này không còn tồn tại',
  'errors.not_git': 'Workspace này không nằm trong repository git',
  'errors.not_image': 'Không phải ảnh PNG, JPEG, GIF, WebP hay SVG',
  'errors.not_in_trash': 'Không còn trong thùng rác',
  'errors.not_mentioned': 'Agent chưa nhắc tới file này',
  'errors.not_linked': 'Đây không phải là worktree liên kết',
  'errors.not_repo': 'Không nằm trong repository git',
  'errors.not_text': 'Chữ không phải UTF-8 hợp lệ',
  'errors.not_tracked': 'Chưa có trong commit gần nhất',
  'errors.open_failed': 'Worktree đã có nhưng workspace của nó không mở được',
  'errors.pane_busy': 'Pane đang chạy một chương trình khác ngoài shell',
  'errors.mode_refused':
    'Chỉ bạn mới chọn được chế độ nới quyền cho agent, trong PWA hoặc ứng dụng desktop',
  'errors.invalid_flag': 'Tham số này không được phép',
  'errors.flags_conflict': 'Tham số vừa được đổi ở nơi khác. Hãy tải lại',
  'errors.flags_unreadable':
    'Không đọc được tham số đã lưu. Hãy sửa hoặc xóa file trên máy host',
  'errors.flags_unavailable': 'Server này không lưu được tham số bổ sung',
  'errors.flags_save_failed': 'Không lưu được tham số trên máy host',
  'errors.start_mode_unreadable':
    'Không đọc được chế độ đã lưu nên agent khởi động từ CLI sẽ hỏi trước. Nếu file do bản Termote mới hơn lưu, hãy cập nhật Termote; nếu không, hãy sửa file trên máy host. Xóa file thì agent khởi động từ CLI lại chạy ở chế độ Tự động',
  'errors.start_mode_unavailable':
    'Server này không lưu được chế độ cho agent khởi động từ CLI',
  'errors.start_mode_save_failed': 'Không lưu được chế độ trên máy host',
  'errors.partial_paste':
    'Ô nhập đang chứa một phần tin nhắn này. Hãy xóa nó trong terminal',
  'errors.paste_not_confirmed': 'Nội dung vừa dán không hiện trong ô nhập',
  'errors.permission': 'Server không ghi được file này',
  'errors.place_moved': 'Place không còn dẫn tới thư mục được phép',
  'errors.place_not_supported': 'Không dùng được trong Place',
  'errors.prompt_changed': 'Màn hình đã đổi. Hãy xem lại hộp thoại',
  'errors.prompt_too_long':
    'Prompt quá dài khi thêm ghi chú của Termote cho agent vào đầu',
  'errors.prompt_expired': 'Hộp thoại này đã được trả lời hoặc đã hết hạn',
  'errors.prompt_answered_elsewhere':
    'Câu hỏi này đã được trả lời trong terminal',
  'errors.prompt_unsupported_shell':
    'Shell này không nhận prompt lúc khởi chạy (chỉ bash, zsh, sh, fish; không có trên Windows)',
  'errors.proposal_gone': 'Đề xuất đã bị thay thế hoặc đã hết hạn',
  'errors.psmux_port_taken':
    'Chương trình của user khác đang giữ port của một phiên psmux. Xem log của server',
  'errors.psmux_ports_unverified':
    'Không biết ai đang giữ port của một phiên psmux. Xem log của server',
  'errors.push_unavailable': 'Server này không gửi được thông báo đẩy',
  'errors.read_only': 'Hệ thống file chỉ cho đọc',
  'errors.recent_unavailable': 'Server này không có danh sách nhóm gần đây',
  'errors.run_not_found': 'Lần chạy này không còn nữa',
  'errors.runs_program':
    'Hệ thống có thể chạy file này như một chương trình. Hãy xác nhận để chạy',
  'errors.sensitive':
    'File này có thể chứa thông tin nhạy cảm. Hãy bấm hiện nội dung trước',
  'errors.session_changed': 'Pane hiện đang chạy một phiên khác',
  'errors.resume_agent_kind':
    'Agent trong tab này không mở được phiên này: hãy mở lại phiên trong tab mới',
  'errors.resume_agent_dir':
    'Phiên này chạy ở thư mục khác với agent trong tab này: hãy mở lại phiên trong tab mới',
  'errors.session_live': 'Phiên này đang chạy ở một tab khác',
  'errors.session_not_found': 'Phiên này không còn trong thư mục này',
  'errors.setup_running':
    'Lệnh thiết lập, dọn dẹp hoặc kiểm tra vẫn đang chạy trong worktree này',
  'errors.check_missing': 'Repo không còn lệnh kiểm tra, hoặc lệnh đã thay đổi',
  'errors.chain_no_check':
    'Việc này phải chờ một việc chưa bật kiểm tra: hãy bật kiểm tra cho việc kia trước',
  'errors.chain_head_unread':
    'Việc sau chưa chạy tiếp từ nhánh này được: worktree phải còn, đang ở đúng nhánh và không còn thay đổi chưa commit',
  'errors.runs_refused':
    'Chưa duyệt việc nào: ít nhất một việc hiện không duyệt được',
  'errors.job_checking':
    'Termote đang chạy kiểm tra cho việc này, hãy chờ xong',
  'errors.client_too_old':
    'Trang này cũ hơn server nên không hiện hết các lệnh sẽ được duyệt. Hãy tải lại trang hoặc cập nhật Termote trên máy này',
  'errors.shell_busy': 'Shell của tab đang bận',
  'errors.shell_refused':
    'Tin nhắn gửi từ CLI không được bắt đầu bằng "!": agent sẽ coi đó là lệnh shell và chạy luôn',
  'errors.shutting_down': 'Server đang tắt',
  'errors.signed_out': 'Phiên đăng nhập này đã kết thúc. Hãy đăng nhập lại',
  'errors.socket_only': 'Chỉ termote agents trên máy này mới làm được việc này',
  'errors.stale_hunk': 'Thay đổi không còn khớp với file',
  'errors.start_failed': 'Không khởi động được agent',
  'errors.start_pending':
    'Herdr vẫn đang xử lý lần khởi động trước trong pane này',
  'errors.start_unknown': 'Khởi động không phản hồi kịp thời',
  'errors.starting': 'Đã có một agent đang khởi động trong pane này',
  'errors.step_not_confirmed': 'Tab không chuyển được',
  'errors.storage_full': 'Bộ nhớ trên máy host đã đầy',
  'errors.symlink': 'Đường dẫn này, hoặc một thư mục cha của nó, là symlink',
  'errors.tab_confirm_required':
    'Herdr cần xác nhận trước khi đóng tab này. Hãy đóng nó trong Herdr',
  'errors.tab_gone': 'Tab đã đóng',
  'errors.target_changed': 'Agent không còn ở pane này',
  'errors.task_not_found': 'Tác vụ này không còn nữa',
  'errors.task_running': 'Tác vụ này đang chạy rồi',
  'errors.tasks_unavailable': 'Server này không có tác vụ',
  'errors.templates_unavailable': 'Server này không có mẫu prompt',
  'errors.text_not_confirmed':
    'Chữ chưa được nhập vào ô trả lời. Hãy kiểm tra trong terminal',
  'errors.text_too_long': 'Chữ quá dài',
  'errors.timeout': 'Quá thời gian chờ. Hãy thử lại',
  'errors.too_large': 'File quá lớn',
  'errors.too_many': 'Đã tới giới hạn. Hãy xóa bớt một mục trước',
  'errors.too_many_asks':
    'Có quá nhiều câu hỏi đang chờ trả lời. Hãy trả lời hoặc đóng bớt một câu trước',
  'errors.too_many_codes':
    'Có quá nhiều mã ghép đang chờ. Hãy dùng một mã hoặc chờ 5 phút',
  'errors.too_many_devices':
    'Có quá nhiều thiết bị đã ghép. Hãy thu hồi một thiết bị trước',
  'errors.too_many_jobs':
    'Kế hoạch đã có quá nhiều việc. Hãy xóa bớt một việc trước',
  'errors.too_many_pixels': 'Ảnh lớn hơn 40 triệu điểm ảnh',
  'errors.trash_unavailable': 'Server này không có thùng rác',
  'errors.unavailable':
    'herdr-core chưa thực hiện được việc này. Hãy thử lại sau giây lát',
  'errors.unencodable': 'Bảng mã của file không lưu được nội dung này',
  'errors.unknown_device': 'Thiết bị này không còn được ghép',
  'errors.unknown_group': 'Nhóm không còn nữa',
  'errors.unknown_pane': 'Pane không còn nữa',
  'errors.unknown_place': 'Place này không còn nữa',
  'errors.unknown_recent': 'Nhóm gần đây này không còn nữa',
  'errors.unknown_session': 'Phiên đăng nhập này không còn nữa',
  'errors.unknown_tab': 'Tab không còn nữa',
  'errors.unknown_task_kind': 'Không rõ loại tác vụ này. Hãy tải lại danh sách',
  'errors.unsupported': 'Không được hỗ trợ ở đây',
  'errors.unsupported_image': 'Chỉ đính kèm được ảnh PNG, JPEG, GIF và WebP',
  'errors.unsupported_shell':
    'Không hỗ trợ shell này (bash, zsh, sh, fish, PowerShell)',
  'errors.unsupported_type': 'Không gửi được loại file này',
  'errors.update_unsupported': 'Không thể cập nhật bản cài này từ đây',
  'errors.upload_busy':
    'Một lượt tải lên khác đang chạy. Hãy thử lại sau giây lát',
  'errors.upload_failed': 'Tải lên không thành công',
  'errors.uploads_unavailable': 'Server này không nhận file tải lên',
  'errors.view_only': 'Thiết bị này chỉ được xem',
  'errors.windows_name':
    'Windows hiểu đường dẫn này theo cách khác (do có \\, dấu phẩy hoặc ký tự tương tự)',
  'errors.worktree_failed': 'Không thay đổi được worktree',
  'errors.worktree_folder_moved':
    'Thư mục của repo này đã bị đổi tên hoặc di chuyển. Hãy vào thư mục mới trong terminal đầu tiên của workspace này, hoặc đóng workspace rồi tạo lại',
  'errors.worktree_not_pushed': 'Worktree có commit chưa push và chưa merge',
  'errors.worktree_occupied':
    'Có terminal đang làm việc trong worktree này. Hãy đóng terminal đó hoặc cho nó sang thư mục khác, rồi xóa lại',
  'errors.worktree_runs_termote':
    'Termote đang chạy từ worktree này: hãy chạy termote start từ một checkout hoặc bản cài khác trước',
  'errors.worktree_setup_conflict':
    'Thiết lập worktree vừa được sửa ở nơi khác. Hãy xem lại',
  'errors.worktree_setup_none': 'Repo này chưa có thiết lập worktree để chạy',
  'errors.worktree_setup_pwa_only':
    'Hãy sửa thiết lập worktree trong trình duyệt đăng nhập bằng mật khẩu, hoặc trên thiết bị đã ghép có toàn quyền',
  'errors.worktree_setup_unavailable':
    'Server này không lưu thiết lập worktree',
  'errors.zellij_socket_dir':
    'Thư mục socket của Zellij không phải của riêng người dùng này',
  'errors.zellij_version_mismatch':
    'Zellij được nâng cấp trong lúc các phiên vẫn đang chạy. Hãy khởi động lại chúng hoặc Termote',
  'errors.plan_limits_off':
    'Tùy chọn đọc thông tin đăng nhập để lấy giới hạn gói đang tắt',
  'errors.plan_limits_throttled':
    'Giới hạn gói vừa được làm mới cách đây chưa tới một phút',
  'errors.plan_limits_statusline_native_only':
    'Chỉ server chạy native mới nhận được status line',
  'errors.plan_limits_statusline_settings_unreadable':
    'Không đọc được settings.json của Claude Code; hãy sửa rồi thử lại',
  'errors.plan_limits_statusline_managed':
    'Status line đang do chính sách của quản trị viên đặt',
  'errors.plan_limits_statusline_busy':
    'settings.json liên tục thay đổi trong lúc Termote ghi; hãy thử lại',
  'errors.plan_limits_statusline_unstable_install':
    'Chỉ khi Termote được cài bằng trình cài đặt hoặc Homebrew, hoặc chạy từ bản checkout, thì mới làm status line được',
  'errors.plan_limits_too_large': 'Yêu cầu quá lớn',
  'errors.plan_limits_failed': 'Không đổi được giới hạn gói',
  'errors.plan_limits_browser_only':
    'Giới hạn gói chỉ bật được từ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp',
  'errors.claude_hook_native_only':
    'Chỉ server chạy native mới nhận được câu hỏi của Claude Code',
  'errors.claude_hook_settings_unreadable':
    'Không đọc được settings.json của Claude Code; hãy sửa rồi thử lại',
  'errors.claude_hook_managed':
    'Hook của Claude Code đang do chính sách của quản trị viên quản lý',
  'errors.claude_hook_busy':
    'settings.json liên tục thay đổi trong lúc Termote ghi; hãy thử lại',
  'errors.claude_hook_unstable_install':
    'Chỉ khi Termote được cài bằng trình cài đặt hoặc Homebrew, hoặc chạy từ bản checkout, thì mới nhận được câu hỏi của Claude Code',
  'errors.claude_hook_old_claude':
    'Cần cài Claude Code 2.1.330 trở lên trên máy chạy Termote (trong PATH của Termote)',
  'errors.claude_hook_browser_only':
    'Mục này chỉ bật được từ trình duyệt đăng nhập bằng mật khẩu hoặc thiết bị đã ghép cặp',
  'errors.alerts_unavailable':
    'Server này không gửi được cảnh báo tới dịch vụ khác',
  'errors.invalid_webhook': 'Nơi nhận không hợp lệ với dịch vụ này',
  'errors.webhook_not_configured': 'Chưa lưu nơi nhận nào',
  'errors.webhook_failed': 'Nơi nhận không nhận tin nhắn thử',
  'errors.run_invalid': 'Cấu hình chạy này không hợp lệ',
  'errors.run_unsupported': 'Server này không tự khởi động được agent đó',
  'errors.run_changed':
    'Việc này đã thay đổi từ lúc bạn xem. Hãy xem lại trước khi duyệt',
  'errors.run_unapproved': 'Việc này đang chờ bạn duyệt cấu hình chạy',
  'errors.run_used':
    'Lần duyệt của việc này chỉ dùng cho một lần khởi động và đã dùng rồi',
  'errors.run_mismatch':
    'Yêu cầu khởi động khác với cấu hình bạn đã duyệt nên chưa khởi động gì',
  'errors.run_stopped':
    'Termote đã dừng khởi động việc này sau một lần lỗi. Hãy bấm Thử lại trong việc',
  'errors.run_approved':
    'Việc này chỉ khởi động đúng như bạn đã duyệt, bằng termote agents start --job',
  'errors.run_no_workspace':
    'Không có workspace nào của repository này đang mở',
  'errors.run_no_folder':
    'Chưa xác định được thư mục để chạy việc này: hãy mở workspace của việc và để mọi pane ở cùng một thư mục',
  'errors.job_waits': 'Việc này đang chờ một việc khác',
  'errors.chain_work_changed':
    'Một việc phải chờ đã thay đổi sau khi đạt kiểm tra. Cần kiểm tra lại, hoặc bạn cho việc sau chạy tiếp',
  'errors.chain_work_unread':
    'Termote không đọc được agent hoặc worktree của một việc phải chờ nên không biết kết quả kiểm tra còn đúng không',
  'errors.chain_repo_unknown':
    'Commit đã đạt của một việc phải chờ không có trong repository này, và Termote không lưu nó thuộc repository nào',
  'errors.chain_head_unknown':
    'Việc sau chưa chạy tiếp từ commit đã đạt được vì Termote không lưu commit đó thuộc repository nào. Hãy bỏ việc này khỏi danh sách phải chờ của các việc sau, hoặc tắt “Chạy ngay khi việc trước qua kiểm tra” ở các việc đó',
  'errors.chain_unmerged':
    'Chưa có commit nào chứa đủ kết quả của các việc trước. Hãy merge các nhánh đó trước',
  'errors.run_none': 'Việc này chưa có cấu hình chạy',
  'errors.run_no_repo':
    'Việc chỉ tự chạy được trong workspace của một repository git',
  'errors.run_bound':
    'Chỉ đổi được cấu hình chạy khi việc còn chờ agent đầu tiên',
  'errors.run_user_only':
    'Chỉ bạn mới làm được việc này, từ trình duyệt đang đăng nhập vào Termote đã mở trang này',
  'errors.run_prompt':
    'Việc tự chạy cần một prompt: không rỗng và không phải lệnh shell',
  'errors.run_prompt_hidden':
    'Prompt có ký tự vô hình. Hãy xóa các ký tự đó rồi thử lại',
  'errors.run_remote':
    'Orchestrator của một Termote khác đã tạo hoặc khởi động việc này, nên orchestrator đó sẽ khởi động việc',
  'errors.job_dispatching': 'Termote đang khởi động agent của việc này',
  'errors.dispatch_changed':
    'Cài đặt vừa thay đổi. Đây là cài đặt hiện tại: hãy xem rồi đổi lại nếu cần',
  'errors.dispatch_invalid':
    'Số agent chạy cùng lúc từ 1 đến 8; các tỉ lệ phần trăm từ 10 đến 100',
  'errors.schedules_unavailable': 'Server này không có lịch chạy',
  'errors.schedule_not_found': 'Lịch này không còn nữa',
  'errors.too_many_schedules': 'Tối đa 50 lịch. Hãy xóa bớt một lịch trước',
  'errors.schedule_changed': 'Lịch đã đổi kể từ lúc bạn xem. Hãy xem lại',
  'errors.schedule_no_missed': 'Lịch này không còn lượt lỡ nào',
  'errors.schedule_run_pending':
    'Chạy bù vẫn đang tạo lượt này, nên chưa bỏ qua được',
  'errors.schedules_unreadable': 'Server không đọc được các lịch',
  'errors.schedule_repo_closed':
    'Không có workspace nào đang mở để chạy lịch này. Hãy mở repository của lịch trước; nếu lịch không đặt nhánh thì phải mở checkout chính',
  'errors.schedule_overlap':
    'Một lượt của lịch này vẫn đang chờ hoặc đang chạy',
  'errors.schedule_no_repo':
    'Lịch chỉ chạy trong workspace của một repository git: hãy chọn một workspace đang mở',
  'errors.schedule_invalid': 'Lịch này không hợp lệ',
  'errors.pr_trigger_not_found': 'Trigger này không còn nữa',
  'errors.too_many_pr_triggers':
    'Tối đa 20 trigger. Hãy xóa bớt một trigger trước',
  'errors.pr_trigger_bypass':
    'Agent của trigger không bao giờ chạy ở chế độ Bỏ qua mọi quyền hay chế độ Tự duyệt của OpenCode, vì agent đọc nội dung do người khác viết',
  'errors.pr_trigger_changed': 'Trigger đã đổi kể từ lúc bạn xem. Hãy xem lại',
  'errors.pr_trigger_base_unknown':
    'Repository không có nhánh này trên GitHub, hoặc gh không xem được repository',
  'errors.pr_author_changed':
    'Có login nay thuộc về một tài khoản GitHub khác với tài khoản đã hiện. Hãy xem lại các tài khoản rồi lưu lại',
  'errors.schedule_proposal_hidden':
    'Prompt có ký tự vô hình. Hãy xóa các ký tự đó rồi thử lại',
  'errors.pr_proposal_hidden':
    'Prompt có ký tự vô hình. Hãy xóa các ký tự đó rồi thử lại',
  'errors.too_many_pr_proposals':
    'Đã có 10 trigger nháp đang chờ. Hãy lưu hoặc bỏ qua bớt một trigger trước',
  'errors.pr_author_unknown': 'Có một login không thuộc tài khoản GitHub nào',
  'errors.pr_trigger_invalid': 'Trigger này không hợp lệ',
  'errors.pr_trigger_placeholder':
    'Prompt dùng một biến trigger không có, hoặc có dấu ngoặc nhọn đứng riêng: muốn viết dấu ngoặc nhọn thì gõ {{ hoặc }}',
  'errors.base_fetch_failed': 'Không lấy được nhánh gốc từ GitHub',
  'errors.base_fetch_config':
    'Termote không lấy gì từ repository này: cấu hình git riêng của nó đặt tùy chọn http hoặc đổi URL, hoặc có quá nhiều mục http và remote (tính cả cấu hình git của bạn) nên không kiểm tra hết được',
  'errors.client_debug_unavailable':
    'Server này không nhận số đo debug giao diện (chạy trong container, hoặc không có thư mục log)',
  'errors.rate_limited': 'Quá nhiều yêu cầu. Hãy thử lại sau ít phút',
  'errors.bad_ui_debug': 'Server từ chối một số đo debug giao diện',
  'errors.ui_debug_write_failed': 'Server không ghi được log debug giao diện',
  'errors.lan_networks_full':
    'Đã có quá nhiều mạng tin cậy. Hãy bỏ bớt một mạng trước',
  'errors.unknown_network': 'Mạng này không còn được tin cậy',
  'errors.network_changed':
    'Máy đã sang mạng khác, hoặc mạng này đã được tin cậy',
  'errors.gate_slots_invalid': 'Số suất phải là số nguyên từ 1 đến 16',
  'errors.gate_settings_unreadable':
    'Không đọc được file cài đặt của gate trên máy này nên chưa có gì thay đổi. Hãy sửa hoặc xóa gate.json trong thư mục cấu hình của Termote',
  'errors.network_unidentified':
    'Không nhận ra được mạng này (router không trả lời) nên không thể tin cậy',
  'errors.network_local_only':
    'Khi tắt đăng nhập, chỉ chính máy chạy Termote mới đổi được mục này',
  'errors.network_save_failed': 'Server không lưu được danh sách mạng tin cậy',
} satisfies Translation<typeof en>
