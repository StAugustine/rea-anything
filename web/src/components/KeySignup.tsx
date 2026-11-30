import styles from "./keysignup.module.css";

const zenmuxSignup = "https://zenmux.ai/invite/AVV2D5";

export function KeySignup() {
  return (
    <a className={styles.signup} href={zenmuxSignup} target="_blank" rel="noopener noreferrer">
      还没有密钥？去 ZenMux 注册
      <span aria-hidden="true"> ↗</span>
      <span className={styles.hidden}>（在新窗口打开）</span>
    </a>
  );
}
