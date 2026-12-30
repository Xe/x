const fname = confext.build({
  name: "ingressd-config",
  description: "Hydaelyn ingressd node config",
  license: "CC0",
  version: "1.0.0",
  goarch: "all",

  build: (out) => {
    $`mkdir -p ${out}/etc`;
    $`cp -avrf ./ingressd-config/etc/. ${out}/etc/`;
  },
});
// cachebuster 247daa2d-eb0a-4c9a-b261-e3069ccd4311
