import Link from "next/link";
import { DemoMap } from "@/components/DemoMap";
import { MiniMap } from "@/components/MiniMap";
import { Footer, Header, siteStyles } from "@/components/Site";
import { Uploader } from "@/components/Uploader";
import { initialOf, platformOf } from "@/lib/format";
import { loadPublic } from "@/lib/server-api";
import styles from "./home.module.css";

export const dynamic = "force-dynamic";

const galleryLimit = 12;

export default async function Home() {
  const gallery = await loadPublic(galleryLimit);
  const sample = gallery[0];
  return (
    <div className={styles.page}>
      <Header width={1240}>
        <nav className={siteStyles.nav} aria-label="主导航">
          <a className={siteStyles.navLink} href="#maps">公开地图</a>
          <a className={siteStyles.navLink} href="#how">怎么运作</a>
          <Link className={siteStyles.navLink} href="/mine">我的地图</Link>
        </nav>
      </Header>

      <section className={styles.hero}>
        <div className={styles.heroText}>
          <p className={styles.eyebrow}>静态逆向 · 仅供学习</p>
          <h1 className={styles.title}>
            每个应用，
            <br />
            都是一张地图。
          </h1>
          <p className={styles.lead}>拖进来，看它怎么搭的、连了谁、哪里值得学。只读，不运行。</p>
          <Uploader />
          {sample ? (
            <Link className={styles.sampleLink} href={`/jobs/${sample.id}/report`}>
              手头没有应用？先看一张别人公开的地图 →
            </Link>
          ) : null}
        </div>
        <div className={styles.heroMap}>
          <DemoMap />
          <span className={styles.demoCaption}>示例 · 开源应用 Level 的真实分析结果</span>
        </div>
      </section>

      <section id="how" className={styles.section}>
        <div className={styles.steps}>
          <div className={styles.step}>
            <span className={styles.stepNumber}>01</span>
            <span className={styles.stepTitle}>拖进来</span>
            <span className={styles.stepBody}>不填表，不选参数。文件只有你和沙箱能访问。</span>
          </div>
          <div className={styles.step}>
            <span className={styles.stepNumber}>02</span>
            <span className={styles.stepTitle}>看它长出来</span>
            <span className={styles.stepBody}>每个发现都是地图上的一个节点，点开就有证据。</span>
          </div>
          <div className={styles.step}>
            <span className={styles.stepNumber}>03</span>
            <span className={styles.stepTitle}>分享一张地图</span>
            <span className={styles.stepBody}>默认私有。入库之前，密钥和个人信息已被抹掉。</span>
          </div>
        </div>
      </section>

      <section id="maps" className={styles.section}>
        <div className={styles.sectionHead}>
          <h2 className={styles.sectionTitle}>最近公开的地图</h2>
        </div>
        {gallery.length === 0 ? (
          <p className={styles.empty}>还没有人公开地图。分析完成后，你可以在报告页把自己的那张设为公开。</p>
        ) : (
          <div className={styles.grid}>
            {gallery.map((item) => {
              const name = item.app_name ?? "未命名应用";
              return (
                <Link key={item.id} href={`/jobs/${item.id}/report`} className={styles.card}>
                  <MiniMap categories={item.categories} initial={initialOf(name)} />
                  <span className={styles.cardBody}>
                    <span className={styles.cardHead}>
                      <span className={styles.cardName}>{name}</span>
                      <span className={styles.cardMeta}>{platformOf(item.kind)}</span>
                    </span>
                    <span className={styles.cardLine}>{item.headline ?? ""}</span>
                  </span>
                </Link>
              );
            })}
          </div>
        )}
      </section>

      <Footer width={1240}>
        <span className={siteStyles.footerText}>rea anything · 只读不运行 · 原始文件 24 小时后删除 · 结果默认私有 · 仅供学习与安全研究参考</span>
        <Link href="/terms">使用条款</Link>
      </Footer>
    </div>
  );
}
