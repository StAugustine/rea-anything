"use client";

import { useEffect, useRef, useState } from "react";
import { noticeFor } from "@/lib/stage";
import type { JobStatus } from "@/lib/types";
import styles from "./notify.module.css";

type Support = "unknown" | "missing" | "default" | "granted" | "denied";

function readSupport(): Support {
  if (typeof Notification === "undefined") return "missing";
  const permission: string = Notification.permission;
  return permission === "granted" || permission === "denied" ? permission : "default";
}

function show(title: string, body: string): boolean {
  try {
    new Notification(title, { body });
    return true;
  } catch {
    return false;
  }
}

function storageKey(jobId: string): string {
  return `notify:${jobId}`;
}

export function useArmed(jobId: string): [boolean, (next: boolean) => void] {
  const [armed, setArmed] = useState(false);
  useEffect(() => {
    const restore = () => {
      try {
        setArmed(window.sessionStorage.getItem(storageKey(jobId)) === "1" && readSupport() === "granted");
      } catch {
        setArmed(false);
      }
    };
    restore();
  }, [jobId]);
  const change = (next: boolean) => {
    setArmed(next);
    try {
      if (next) window.sessionStorage.setItem(storageKey(jobId), "1");
      else window.sessionStorage.removeItem(storageKey(jobId));
    } catch {
      return;
    }
  };
  return [armed, change];
}

export function useNotices(armed: boolean, status: JobStatus, name: string) {
  const previous = useRef(status);
  useEffect(() => {
    const notice = noticeFor(previous.current, status, name);
    previous.current = status;
    if (!armed || notice === undefined || readSupport() !== "granted" || document.visibilityState === "visible") return;
    show(notice.title, notice.body);
  }, [armed, status, name]);
}

export function NotifyToggle({ armed, onChange, label }: { armed: boolean; onChange: (next: boolean) => void; label: string }) {
  const [support, setSupport] = useState<Support>("unknown");
  const [broken, setBroken] = useState(false);

  useEffect(() => {
    const update = () => setSupport(readSupport());
    update();
  }, []);

  async function toggle() {
    if (armed) {
      onChange(false);
      return;
    }
    if (readSupport() === "default") {
      try {
        await Notification.requestPermission();
      } catch {
        setSupport("denied");
        return;
      }
    }
    const permission = readSupport();
    setSupport(permission);
    if (permission !== "granted") return;
    const works = show("通知已开启", "分析有进展时将通过浏览器通知提醒你。");
    setBroken(!works);
    onChange(works);
  }

  if (support === "unknown" || support === "missing") return null;
  const on = armed && support === "granted";
  const note = broken
    ? "当前浏览器无法发送网页通知，开启失败。"
    : support === "denied"
      ? "浏览器已屏蔽通知权限，请在站点设置中手动开启。"
      : "使用浏览器通知，仅在当前标签页保持打开且切至后台时触发。";
  return (
    <div className={styles.notify}>
      <button type="button" className={styles.toggle} aria-pressed={on} onClick={() => void toggle()}>
        {label}
      </button>
      <span className={styles.note} role="status">
        {on ? `已开启。${note}` : note}
      </span>
    </div>
  );
}
