import { defineConfig } from "astro/config";

export default defineConfig({
  output: "static",
  build: { format: "directory" },
  // Les espaces entre éléments en ligne doivent rester tels qu'écrits.
  compressHTML: false,
  devToolbar: { enabled: false },
});
