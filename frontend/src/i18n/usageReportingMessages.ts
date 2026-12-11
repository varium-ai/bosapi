export const usageReportingEnglish = {
  title: 'Installation telemetry',
  notice:
    'Enabled by default on an installation without a saved choice. Your choice persists across restarts. This deployment sends only its random installation ID, build version, platform and daily running heartbeat to the configured receiver. No business content, user content or credentials are collected. Disable it here or through deployment configuration without affecting the gateway or local features.',
  disabled: 'Disabled',
  enabled: 'Enabled',
  forced_disabled: 'Disabled by deployment configuration',
  unavailable: 'Unavailable',
  switch: 'Enable installation telemetry',
  receiver: 'Receiver',
  missing: 'Not configured',
  calendar: 'Business calendar',
  frequency:
    'Installation metadata is queued when enabled. A current-day running heartbeat is generated once a day between 00:15 and 00:45 UTC+0; downtime is never backfilled as historical activity.',
  fields: 'Reported fields',
  fields_help:
    'Only schema version, random report/installation/epoch IDs, report kind, generation time, build version, OS and architecture. Daily heartbeats additionally include the current date and its time zone.',
  privacy:
    'No user ID, email, organization name, API key, request ID, model, provider name, cost, prompt, response, error content, IP or hostname is included. The random deployment ID links daily reports; it is a pseudonymous identifier.',
  retention:
    'Unsent reports are retained for up to 7 days, with at most 16 pending reports. Payloads are removed on success, permanent failure, expiry or disable. Local task metadata and operation records are retained for 30 days. The receiver operator supplies its own retention and deletion policy.',
  close_help:
    'Disabling cancels local delivery and clears pending report bodies. Other replicas stop within 30 seconds. Reports already received cannot be recalled. Re-enabling starts a new collection period without backfilling earlier periods.',
  limitation:
    'Telemetry never reads business usage logs or reports usage counts, Token counts or API categories. Only deployments with telemetry enabled and working connectivity are covered. No analytics dashboard is included in this client.',
  last_success: 'Last successful delivery',
  next: 'Next scheduled activity',
  pending: 'Pending reports',
  dropped: 'Reports dropped at queue limit',
  last_error: 'Last failure',
  none: 'None',
  preview: 'Preview report',
  preview_title: 'Report preview',
  template: 'Telemetry is off: this is an installation-only template. No business logs were read.',
  preview_help:
    'Installation-only preview. Nothing is queued or sent. Preview is limited to once every 10 seconds per replica.',
  enable_title: 'Enable installation telemetry?',
  enable_confirm: 'Enable',
  disable: 'Disable',
  saved: 'Telemetry switch saved persistently',
  failed: 'Usage reporting operation failed',
  reset: 'Reset deployment identity',
  reset_title: 'Reset this deployment identity?',
  reset_help:
    'Use after cloning a database into an independent deployment. Reporting must be disabled. Pending reports are cleared; the next enable starts a new collection period.',
  reset_done: 'Deployment identity reset',
  reason_forced_disabled:
    'Reporting is disabled by deployment configuration. Restart with an updated configuration to change this.',
  reason_endpoint_missing:
    'The receiving endpoint has not been included in this build. The project maintainer must set it before release.',
  reason_invalid_endpoint:
    'The configured receiving endpoint is invalid. HTTPS is required; credentials, query strings and fragments are prohibited.',
  reason_invalid_timeout: 'The reporting HTTP timeout must be between 1 and 10 seconds.',
  reason_invalid_force_disabled: 'The force-disable configuration must be exactly true or false.',
  reason_database_unavailable: 'Persistent MySQL storage is unavailable. Reporting has stopped.',
  reason_configuration_unavailable:
    'The persisted reporting configuration could not be read. Reporting has stopped.',
  error_network_error: 'Network error or timeout',
  error_receiver_rejected: 'Receiver permanently rejected the report',
  error_receiver_temporary: 'Receiver temporarily unavailable; retry scheduled',
  error_report_expired: 'Report expired',
  error_queue_limit: 'Oldest pending reports discarded at queue limit',
  error_window_incomplete: 'Skipped a window without confirmed log coverage',
  error_aggregation_failed: 'Aggregation failed; retry scheduled',
  error_invalid_payload: 'Invalid report payload',
};

export const usageReportingChinese: typeof usageReportingEnglish = {
  title: '安装量遥测',
  notice:
    '未保存过开关设置的部署默认开启安装量遥测，您的选择持久化保存，重启后保留。仅向配置的接收方发送随机部署标识、构建版本、平台及每日运行心跳。业务正文、用户内容和完整凭证均不采集。可在此页面或通过部署配置关闭，不影响网关、本地日志或其他本地功能。',
  disabled: '已关闭',
  enabled: '已开启',
  forced_disabled: '部署配置强制关闭',
  unavailable: '不可用',
  switch: '启用安装量遥测',
  receiver: '接收地址',
  missing: '未配置',
  calendar: '业务日历',
  frequency:
    '开启时立即排入部署元信息报告；每天 UTC+0 00:15～00:45 生成当日运行心跳，停机期间不补造历史在线记录。',
  fields: '上报字段',
  fields_help:
    '仅包含协议版本、随机报告／部署／启用周期标识、报告类型、生成时间、构建版本、操作系统和架构；每日心跳额外包含当日日期及时区。',
  privacy:
    '不发送用户 ID、邮箱、组织名称、API Key、请求 ID、模型、供应商名称、金额、Prompt、响应、错误正文、IP 或主机名。随机部署 ID 用于关联日报，属于假名标识。',
  retention:
    '未发送报告最长保留 7 天，最多 16 份；成功、永久失败、过期或关闭后清除正文。本地任务元数据及操作记录保留 30 天。接收方的保留期限及删除申请方式由接收服务维护方另行提供。',
  close_help:
    '关闭会取消本副本发送并清除待发送正文，其他副本最迟 30 秒内停止。已到达接收方的数据无法撤回。重新开启使用新周期，不补传之前的数据。',
  limitation:
    '遥测不读取业务用量日志，不发送业务计数、Token 数或接口分类。仅覆盖遥测已启用且成功联网的部署。本客户端不包含统计仪表盘。',
  last_success: '最近成功时间',
  next: '下次计划时间',
  pending: '待发送报告',
  dropped: '队列超限丢弃数',
  last_error: '最近失败',
  none: '暂无',
  preview: '预览报告',
  preview_title: '报告预览',
  template: '当前未启用：显示最小安装信息模板，不读取业务日志。',
  preview_help: '仅预览最小安装与运行信息，不入队、不联网。每副本每 10 秒最多预览一次。',
  enable_title: '开启安装量遥测？',
  enable_confirm: '开启',
  disable: '关闭',
  saved: '遥测开关已持久化保存',
  failed: '统计操作失败',
  reset: '重置部署身份',
  reset_title: '重置当前部署身份？',
  reset_help:
    '用于将克隆数据库作为独立部署。仅关闭时可操作，会清空待发送报告；下次开启使用新的统计周期。',
  reset_done: '部署身份已重置',
  reason_forced_disabled: '由部署环境配置强制关闭，需修改部署配置并重启后才能开启。',
  reason_endpoint_missing: '当前构建尚未内置接收地址，需要项目维护方填写固定地址后重新构建。',
  reason_invalid_endpoint: '接收地址配置无效：必须使用 HTTPS，且不能包含凭据、查询参数或片段。',
  reason_invalid_timeout: '统计 HTTP 超时必须在 1～10 秒之间。',
  reason_invalid_force_disabled: '强制关闭配置必须严格填写 true 或 false。',
  reason_database_unavailable: 'MySQL 持久化存储不可用，统计已停止。',
  reason_configuration_unavailable: '无法读取持久化统计配置，统计已停止。',
  error_network_error: '网络异常或超时',
  error_receiver_rejected: '接收方永久拒收，已停止重试',
  error_receiver_temporary: '接收方暂时不可用，已安排重试',
  error_report_expired: '报告已过期',
  error_queue_limit: '队列超限，已丢弃最旧待发送报告',
  error_window_incomplete: '无法确认日志覆盖完整，已跳过该窗口',
  error_aggregation_failed: '汇总失败，已安排重试',
  error_invalid_payload: '报告正文无效',
};

export const usageReportingTraditionalChinese: typeof usageReportingEnglish = {
  title: '安裝遙測',
  notice:
    '未儲存偏好的部署預設啟用安裝遙測。您的選擇會保留，重新啟動後仍有效。系統僅會向已設定的接收端傳送隨機部署 ID、建置版本、平台，以及每日運作心跳訊號。不收集業務內容、使用者內容或憑證。您可以在此處或透過部署設定停用遙測，不影響閘道、記錄或其他本機功能。',
  disabled: '已關閉',
  enabled: '已開啟',
  forced_disabled: '部署設定強制關閉',
  unavailable: '無法使用',
  switch: '啟用安裝遙測',
  receiver: '接收端位址',
  missing: '未設定',
  calendar: '業務日曆',
  frequency:
    '啟用後會立即將部署中繼資料報告加入佇列。系統每天在 UTC+0 的 00:15～00:45 產生當日的運作心跳訊號；不會補報停機期間的紀錄。',
  fields: '回報欄位',
  fields_help:
    '只包含通訊協定版本、隨機的報告／部署／啟用週期 ID、報告類型、產生時間、建置版本、作業系統和架構。每日心跳另包含當天日期與時區。',
  privacy:
    '不會傳送使用者 ID、電子郵件地址、組織名稱、API Key、請求 ID、模型、供應商名稱、金額、提示詞、回應、錯誤內容、IP 或主機名稱。隨機部署 ID 用來關聯每日報告，屬於假名識別碼。',
  retention:
    '未傳送的報告最多保留 7 天，最多 16 份。傳送成功、永久失敗、逾期或停用後，系統會刪除報告內容。本機作業中繼資料及操作記錄會保留 30 天。接收服務的維護者另行提供接收端的保留期限與刪除申請方式。',
  close_help:
    '停用後會取消此副本的傳送並清除待傳送的報告內容，其他副本最晚會在 30 秒內停止傳送。接收端已收到的資料無法撤回。重新啟用會開始新的收集週期，不會補傳過往資料。',
  limitation:
    '遙測不會讀取業務用量記錄，也不會傳送業務計數、Token 數量或 API 分類。只涵蓋已啟用遙測且可連線的部署。此用戶端不提供統計儀表板。',
  last_success: '最近成功時間',
  next: '下次排定時間',
  pending: '待傳送報告',
  dropped: '佇列超限捨棄數',
  last_error: '最近失敗',
  none: '暫無',
  preview: '預覽報告',
  preview_title: '報告預覽',
  template: '目前未啟用：顯示最小安裝資訊範本，不讀取業務記錄。',
  preview_help:
    '預覽只包含基本安裝與運作資訊，不會加入佇列、連線或傳送資料。每個副本每 10 秒最多可預覽一次。',
  enable_title: '要啟用安裝遙測嗎？',
  enable_confirm: '開啟',
  disable: '關閉',
  saved: '已儲存遙測設定，重新啟動後仍會保留',
  failed: '統計操作失敗',
  reset: '重設部署身分',
  reset_title: '重設目前部署身分？',
  reset_help:
    '複製資料庫成為獨立部署後，可使用此功能。操作前請停用遙測。系統會清除待傳送的報告；下次啟用時會開始新的收集週期。',
  reset_done: '部署身分已重設',
  reason_forced_disabled: '由部署環境設定強制關閉，需修改部署設定並重啟後才能開啟。',
  reason_endpoint_missing: '目前建置尚未內建接收位址，需要專案維護方填寫固定位址後重新建置。',
  reason_invalid_endpoint: '接收端位址無效：必須使用 HTTPS，且不得包含憑證、查詢參數或片段。',
  reason_invalid_timeout: '遙測 HTTP 逾時值必須介於 1 至 10 秒之間。',
  reason_invalid_force_disabled: '強制關閉設定必須嚴格填寫 true 或 false。',
  reason_database_unavailable: 'MySQL 持久性儲存無法使用，統計已停止。',
  reason_configuration_unavailable: '無法讀取持續保存統計設定，統計已停止。',
  error_network_error: '網路異常或逾時',
  error_receiver_rejected: '接收方永久拒收，已停止重試',
  error_receiver_temporary: '接收方暫時無法使用，已安排重試',
  error_report_expired: '報告已過期',
  error_queue_limit: '佇列超限，已捨棄最舊待傳送報告',
  error_window_incomplete: '無法確認記錄完整，已略過這段期間',
  error_aggregation_failed: '彙總失敗，已安排重試',
  error_invalid_payload: '報告內文無效',
};
