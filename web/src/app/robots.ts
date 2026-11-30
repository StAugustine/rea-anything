import type { MetadataRoute } from "next";

export const dynamic = "force-dynamic";

const privatePaths = ["/api/", "/mine", "/compare"];

export default function robots(): MetadataRoute.Robots {
  if (process.env.SITE_INDEXABLE !== "1") return { rules: { userAgent: "*", disallow: "/" } };
  return { rules: { userAgent: "*", allow: "/", disallow: privatePaths } };
}
