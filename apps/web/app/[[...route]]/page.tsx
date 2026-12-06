import { notFound } from 'next/navigation';
import { Converge } from '../converge';

export default async function Page({ params }: { params: Promise<{ route?: string[] }> }) {
  const { route = [] } = await params;
  const [section, id] = route;
  if (route.length === 0) return <Converge section="discover" />;
  if (route.length === 1 && ['mine', 'publish', 'profile', 'signin', 'register', 'verify-email'].includes(section)) {
    return <Converge section={section} />;
  }
  if (route.length === 2 && section === 'projects' && /^[1-9]\d*$/.test(id)) {
    return <Converge section="project" projectId={id} />;
  }
  notFound();
}
