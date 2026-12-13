import { sveltekit } from "@sveltejs/kit/vite";
import { defineConfig } from "vite";
import { readFileSync } from "fs";
import { SvelteKitPWA } from "@vite-pwa/sveltekit";
const pkg = JSON.parse(readFileSync("package.json", "utf8"));

export default defineConfig({
	plugins: [
		sveltekit(),
		SvelteKitPWA({
			// Not Watcharr's file names: browsers that ran it at the same address
			// still hold its manifest and icons in cache.
			manifestFilename: "tickarr.webmanifest",
			manifest: {
				name: "Tickarr",
				short_name: "Tickarr",
				description: "Your movie and show watched list.",
				background_color: "#E06C6C",
				theme_color: "#E06C6C",
				categories: ["entertainment"],
				start_url: "/",
				scope: "/",
				display: "standalone",
				icons: [
					{
						src: "/tickarr-144.png",
						sizes: "144x144",
						type: "image/png",
					},
					{
						src: "/tickarr-192.png",
						sizes: "192x192",
						type: "image/png",
					},
					{
						src: "/tickarr-512.png",
						sizes: "512x512",
						type: "image/png",
					},
					{
						src: "/tickarr-maskable.png",
						sizes: "512x512",
						type: "image/png",
						purpose: "maskable",
					},
					{
						src: "/tickarr-monochrome.png",
						sizes: "512x512",
						type: "image/png",
						purpose: "monochrome",
					},
				],
			},
			devOptions: {
				enabled: true,
			},
		}),
	],
	define: {
		__WATCHARR_VERSION__: JSON.stringify(pkg.version),
	},
});
