import type { Metadata } from 'next';
import type { ReactNode } from 'react';
import './globals.css';

export const metadata: Metadata = {
  title: 'Converge · Student projects across Sri Lanka',
  description: 'Find teammates across Sri Lankan universities and build a passion project, hackathon entry, or startup together.',
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return <html lang="en"><body>{children}</body></html>;
}
