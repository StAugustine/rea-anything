package endpoint

import "strings"

var operatorGroups = map[string][]string{
	"字节跳动":       {"bytedance.com", "bytedance.net", "byted.org", "amemv.com", "douyin.com", "douyinpic.com", "douyincdn.com", "douyinvod.com", "snssdk.com", "pstatp.com", "byteimg.com", "bytecdn.cn", "zijieapi.com", "toutiao.com", "ixigua.com", "larkoffice.com", "larksuite.com", "feishu.cn", "volces.com", "volcengine.com", "volcengineapi.com", "ibytedtos.com", "pangle.io", "pangolin-sdk-toutiao.com", "tiktok.com", "tiktokv.com", "tiktokcdn.com", "capcut.com"},
	"腾讯":         {"tencent.com", "qq.com", "wechat.com", "weixin.com", "gtimg.cn", "gtimg.com", "qpic.cn", "qlogo.cn", "myqcloud.com", "tencentcloudapi.com", "tencent-cloud.com", "qcloud.com", "gdt.qq.com"},
	"阿里巴巴":       {"alibaba.com", "alibabacloud.com", "aliyun.com", "aliyuncs.com", "alicdn.com", "alipay.com", "alipayobjects.com", "taobao.com", "tmall.com", "dingtalk.com", "umeng.com", "umengcloud.com", "amap.com", "autonavi.com"},
	"百度":         {"baidu.com", "bdstatic.com", "bcebos.com", "bdimg.com", "baidubce.com"},
	"快手":         {"kuaishou.com", "gifshow.com", "kwai.com", "kwaicdn.com", "yximgs.com"},
	"小米":         {"xiaomi.com", "xiaomi.net", "mi.com", "miui.com"},
	"华为":         {"huawei.com", "hicloud.com", "dbankcloud.com", "dbankcloud.cn", "huaweicloud.com"},
	"Google":     {"google.com", "googleapis.com", "gstatic.com", "googlevideo.com", "firebaseio.com", "crashlytics.com", "doubleclick.net", "google-analytics.com", "googletagmanager.com", "googlesyndication.com", "app-measurement.com", "youtube.com", "android.com", "golang.org", "go.dev"},
	"Apple":      {"apple.com", "icloud.com", "mzstatic.com", "itunes.com", "cdn-apple.com"},
	"Microsoft":  {"microsoft.com", "live.com", "msn.com", "windows.com", "azure.com", "office.com", "office.net", "bing.com", "visualstudio.com", "nuget.org", "msftconnecttest.com", "msauth.net", "microsoftonline.com"},
	"GitHub":     {"github.com", "githubusercontent.com", "githubassets.com"},
	"Meta":       {"facebook.com", "facebook.net", "fbcdn.net", "instagram.com", "whatsapp.com", "whatsapp.net", "meta.com"},
	"Amazon":     {"amazon.com", "amazontrust.com"},
	"Cloudflare": {"cloudflare.com", "cloudflare-dns.com"},
	"Sentry":     {"sentry.io"},
}

var operators = indexOperators()

func indexOperators() map[string]string {
	index := map[string]string{}
	for operator, domains := range operatorGroups {
		for _, domain := range domains {
			index[domain] = operator
		}
	}
	return index
}

func OperatorOf(host string) string {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for candidate := host; candidate != ""; {
		if operator, ok := operators[candidate]; ok {
			return operator
		}
		_, rest, found := strings.Cut(candidate, ".")
		if !found {
			return ""
		}
		candidate = rest
	}
	return ""
}
