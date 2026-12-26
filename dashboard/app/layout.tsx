import type { ReactNode } from "react";
import "./globals.css";

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body className="bg-[#141416] text-[#E8DEC8] antialiased">
        {children}
      </body>
    </html>
  );
}
