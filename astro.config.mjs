import { defineConfig } from "astro/config";

export default defineConfig({
  output: "static",
  build: { format: "directory" },
  // Whitespace between inline elements must stay as written.
  compressHTML: false,
  devToolbar: { enabled: false },
});
