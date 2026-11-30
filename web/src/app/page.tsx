import Link from "next/link";
import { MapGrid } from "@/components/MapGrid";
import { ProductWindow } from "@/components/ProductWindow";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import { Uploader } from "@/components/Uploader";
import { formatBytes, retentionText } from "@/lib/format";
import { loadFormats, loadJob, loadPublic } from "@/lib/server-api";
import styles from "./home.module.css";

export const dynamic = "force-dynamic";

const galleryLimit = 12;
const typicalTime = "2–10 分钟";

export default async function Home() {
  const [gallery, support] = await Promise.all([loadPublic(galleryLimit), loadFormats()]);
  const sample = gallery[0];
  const shown = sample ? await loadJob(sample.id, false) : undefined;
  const analysed = support.formats.filter((format) => format.support !== "unsupported").length;
  const keeps = retentionText(support.uploadTtlSeconds);
  const facts = [
    analysed > 0 ? `${analysed} 种格式` : "",
    support.maxUploadBytes > 0 ? `最大 ${formatBytes(support.maxUploadBytes)}` : "",
    `通常 ${typicalTime}`,
    `原始文件 ${keeps}删除`,
  ].filter((part) => part !== "");
  return (
    <div className={styles.page}>
      <Header>
        <SiteNav />
      </Header>

      <section className={styles.hero}>
        <span className={styles.pill}>
          <span className={styles.pillDot} aria-hidden="true" />
          静态逆向 · 只读，不运行
        </span>
        <h1 className={styles.title}>
          每个应用，
          <br />
          都是一张地图。
        </h1>
        <p className={styles.lead}>拖进安装包，看它怎么搭的、连了谁、要了什么。</p>
        <div className={styles.heroActions}>
          <a className={styles.primary} href="#upload">
            选择安装包
          </a>
          {sample ? (
            <Link className={styles.secondary} href={`/jobs/${sample.id}/report`}>
              看一张公开的地图
            </Link>
          ) : null}
        </div>
        <span className={styles.heroFacts}>
          {facts.join(" · ")} ·{" "}
          <Link className={styles.tapLink} href="/formats">
            每种格式看什么
          </Link>
        </span>
      </section>

      {shown && shown.findings.length > 0 ? (
        <section className={styles.showcase} aria-label="示例">
          <ProductWindow job={shown} />
        </section>
      ) : null}

      <section className={styles.band} aria-label="数字">
        <dl className={styles.stats}>
          <div className={styles.stat}>
            <dt>0 行</dt>
            <dd>被执行。只读，不运行、不调试</dd>
          </div>
          <div className={styles.stat}>
            <dt>{typicalTime}</dt>
            <dd>一张 20 个节点左右的地图；小安装包两三分钟，大的原生程序十分钟上下</dd>
          </div>
          <div className={styles.stat}>
            <dt>{support.uploadTtlSeconds > 0 ? keeps : "到期"}</dt>
            <dd>原始文件自动删除，只有你和沙箱能访问</dd>
          </div>
          <div className={styles.stat}>
            <dt>入库前</dt>
            <dd>按规则隐去密钥、令牌、邮箱和手机号</dd>
          </div>
        </dl>
      </section>

      <section id="how" className={styles.block}>
        <h2 className={styles.heading}>
          每个发现，
          <br />
          都带着出处。
        </h2>
        <div className={styles.features}>
          <div className={styles.feature}>
            <div className={`${styles.featureArt} ${styles.featureCode}`} aria-hidden="true">
              <span className={styles.featureDim}>OrientationProvider#getRequiredSensors</span>
              <span>return Collections.singletonList(1);</span>
              <span className={styles.featureResult}>→ 只用加速度计</span>
            </div>
            <h3 className={styles.featureTitle}>指到类和方法</h3>
            <p className={styles.featureText}>每个节点都写着在哪个类、哪个文件、哪项检查里看到的，自己去核对。</p>
          </div>
          <div className={styles.feature}>
            <div className={`${styles.featureArt} ${styles.featureChips}`} aria-hidden="true">
              <span className={styles.featureChip}>
                <span className={styles.featureDot} />
                单 Activity 结构<span className={styles.featureDim}>看到的</span>
              </span>
              <span className={`${styles.featureChip} ${styles.featureChipInferred}`}>
                <span className={`${styles.featureDot} ${styles.featureDotInferred}`} />
                WAKE_LOCK 疑未用<span className={styles.featureDim}>推断的</span>
              </span>
            </div>
            <h3 className={styles.featureTitle}>分清看到与推断</h3>
            <p className={styles.featureText}>实线是代码里直接出现的，虚线是由几处线索推出来的，可能有误。</p>
          </div>
          <div className={styles.feature}>
            <div className={`${styles.featureArt} ${styles.featureCode}`} aria-hidden="true">
              <span>
                api_key = &quot;<span className={styles.featureMask}>[redacted:secret-value]</span>&quot;
              </span>
              <span>
                auth = &quot;Bearer <span className={styles.featureMask}>[redacted:bearer-token]</span>&quot;
              </span>
              <span className={styles.featureDim}>sha256 fbe2fa19… 保留</span>
            </div>
            <h3 className={styles.featureTitle}>入库前脱敏</h3>
            <p className={styles.featureText}>密钥、令牌、证书、邮箱和手机号按规则在服务端隐去，不靠前端遮挡；程序连向的地址照原样保留。规则认不出的不在其中。</p>
          </div>
          <div className={styles.feature}>
            <div className={`${styles.featureArt} ${styles.featureChips}`} aria-hidden="true">
              <span className={styles.featureSwitch}>
                <span className={styles.featureSwitchOn}>仅自己</span>
                <span>公开</span>
              </span>
            </div>
            <h3 className={styles.featureTitle}>默认私有</h3>
            <p className={styles.featureText}>自己决定要不要公开。公开的只是地图和报告，原始文件永远不公开。</p>
          </div>
        </div>
      </section>

      <section id="upload" className={styles.block}>
        <h2 className={styles.heading}>
          拖进来。
          <br />
          看它长出来。
        </h2>
        <div className={styles.uploadCard}>
          <Uploader />
        </div>
      </section>

      <section id="maps" className={`${styles.block} ${styles.gallery}`}>
        <div className={`${styles.sectionHead} ${styles.galleryHead}`}>
          <h2 className={styles.sectionTitle}>最近公开的地图</h2>
          <Link className={styles.tapLink} href="/maps">
            搜索全部公开地图 →
          </Link>
        </div>
        <MapGrid items={gallery}>
          <div className={styles.slot}>
            <span className={styles.slotTitle}>你的地图可以在这里</span>
            <span className={styles.slotText}>分析完成后，在报告页把「仅自己」切到「公开」。</span>
          </div>
        </MapGrid>
      </section>

      <SiteFooter />
    </div>
  );
}
