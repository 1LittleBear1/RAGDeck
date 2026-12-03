import { PublicSharePage } from '@/components/share/public-share-page';

interface ShareRoutePageProps {
  params: {
    token: string;
  };
}

/** 独立免登录只读分享访客页。 */
export default function ShareRoutePage({ params }: ShareRoutePageProps) {
  return <PublicSharePage key={params.token} token={params.token} />;
}
