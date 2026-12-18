/**
 * 全局登录态。
 *
 * layout 负责首次探测（GET /api/auth/me），接口层在 401 时把 authenticated 置回 false；
 * 组件（登录页、导入框、设置页）只读 required/authenticated 决定要不要令牌输入。
 */
export const auth = $state({
  checked: false,
  /** 服务端启用了登录门禁（配了 ZHICHANG_TOKEN 或 ZHICHANG_SETTINGS_TOKEN） */
  required: false,
  authenticated: false
});
