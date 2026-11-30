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
      <Footer width={1240}>
        <span className={siteStyles.footerText}>「我的地图」基于当前浏览器的本地匿名凭证列出。更换浏览器或清除站点数据后，私有记录将无法找回。</span>
      </Footer>
    </div>
  );
}
