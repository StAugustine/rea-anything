"use client";

import styles from "./notice.module.css";

export const noticeStorageKey = "rea.notice.dismissed";
export const noticeAttribute = "data-notice";

export const noticeBootScript = `try{if(localStorage.getItem(${JSON.stringify(noticeStorageKey)})==="1"){document.documentElement.setAttribute(${JSON.stringify(noticeAttribute)},"dismissed")}}catch(e){}`;

function dismiss() {
  document.documentElement.setAttribute(noticeAttribute, "dismissed");
  try {
    window.localStorage.setItem(noticeStorageKey, "1");
  } catch {
    return;
  }
}

export function SiteNotice() {
  return (
    <aside className={styles.notice} aria-label="使用须知">
      <svg aria-hidden="true" className={styles.icon} width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
        <path d="M12 3l10 18H2z" />
        <path d="M12 10v5M12 18v.5" />
      </svg>
      <p className={styles.text}>
        仅供学习与安全研究参考。rea anything 不提供破解、绕过授权或付费校验、去除 DRM、生成注册机或补丁等功能，也不分发任何安装包。结果由模型自动生成，可能有误，请以证据为准。
      </p>
      <button type="button" className={styles.close} onClick={dismiss} aria-label="关闭须知">
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
          <path d="M6 6l12 12M18 6L6 18" />
        </svg>
      </button>
    </aside>
  );
}
