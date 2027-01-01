import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  root: import.meta.dirname,
  publicDir: "../../public",
  plugins: [react()],
  server: { host: "127.0.0.1", port: 58081, strictPort: true },
});
