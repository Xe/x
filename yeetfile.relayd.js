const packages = {
  ingressd: {},
  relayd: {},
  sakurajima: {},
};
const goarch = "amd64";

packages["ingressd"][goarch] = sysext.build({
  name: "ingressd",
  description: "ingress for my homelab",
  homepage: "https://within.website",
  license: "CC0",
  goarch,

  documentation: {
    LICENSE: "LICENSE",
  },

  build: ({ bin, systemd }) => {
    $`go build -o ${bin}/ingressd -ldflags '-s -w -extldflags "-static"' ./cmd/ingressd`;
    file.install(
      "./cmd/ingressd/ingressd.service",
      `${systemd}/ingressd.service`,
    );
  },
});

packages["relayd"][goarch] = sysext.build({
  name: "relayd",
  description: "TLS termination and client fingerprinting",
  homepage: "https://within.website",
  license: "CC0",
  goarch: goarch,

  documentation: {
    LICENSE: "LICENSE",
  },

  configFiles: {
    "cmd/relayd/relayd.hcl": "/etc/within.website/x/relayd.hcl",
  },

  build: ({ bin, systemd }) => {
    $`go build -o ${bin}/relayd ./cmd/relayd`;
    file.install("./cmd/relayd/relayd.service", `${systemd}/relayd.service`);
  },
});

packages["sakurajima"][goarch] = sysext.build({
  name: "sakurajima",
  description:
    "HTTP reverse proxy with TLS termination and client fingerprinting",
  homepage: "https://within.website",
  license: "CC0",
  goarch,

  documentation: {
    LICENSE: "LICENSE",
    "cmd/sakurajima/sakurajima.hcl": "sakurajima.hcl.example",
    "cmd/sakurajima/README.md": "README.md",
  },

  build: ({ bin, systemd }) => {
    $`CGO_ENABLED=0 go build -o ${bin}/sakurajima -ldflags '-s -w' ./cmd/sakurajima`;
    file.install(
      "./cmd/sakurajima/sakurajima.service",
      `${systemd}/sakurajima.service`,
    );
  },
});

const signingFingerprint = "9CA5FE49C2CBD33A14624BA99A78E763C671314F";

Object.entries(packages).forEach(([package, arches]) => {
  Object.entries(arches).forEach(([goarch, fname]) => {
    const release = sysupdate.build({
      component: package,
      version: git.tag(),
      goarch,
      image: fname,
      baseURL: "https://files.xeiaso.net/pkg/sysupdate/stable",
      type: "sysext",
      outputDir: `var/sysupdate/`,
      signingFingerprint,
    });

    sysupdate.publish({
      ...release,
      destination: "s3://xedn/pkg/sysupdate/stable",
      signingFingerprint,
    });
  });
});
