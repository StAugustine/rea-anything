import type { Metadata } from "next";
import { MineList } from "@/components/MineList";
import { Footer, Header, SiteNav, siteStyles } from "@/components/Site";

export const metadata: Metadata = { title: "我的地图", robots: { index: false } };

export default function MinePage() {
  return (
    <div>
      <Header>
        <SiteNav current="mine" />
      </Header>
      <MineList />
      <Footer width={960}>
        <span className={siteStyles.footerText}>「我的地图」凭这台设备浏览器里的匿名凭证列出。换浏览器或清除站点数据后，私有结果就找不回来了。</span>
      </Footer>
    </div>
  );
}
