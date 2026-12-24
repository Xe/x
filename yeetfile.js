yeet.setenv("KO_DOCKER_REPO", "ghcr.io/xe/x");
yeet.setenv("SOURCE_DATE_EPOCH", $`git log -1 --format='%ct'`.trim());
yeet.setenv("VERSION", git.tag());

programs = [
  "aerial",
  "amano",
  "design.within.website",
  "future-sight",
  "httpdebug",
  "quickserv",
  "relayd",
  // "mi",
  //"mimi",
  "reverseproxyd",
  "reviewbot",
  "sapientwindex",
  "stickers",
  "todayinmarch2020",
  "uncle-ted",
  "within.website",
].join(",");

$`ko build --platform=all --base-import-paths --tags=latest,${git.tag()} ./cmd/{${programs}}`;
$`docker buildx bake --push`;

yeet.setenv("CGO_ENABLED", "0");

const pkgs = [];

["amd64", "arm64", "ppc64le", "riscv64"].forEach((goarch) => {
  [deb, rpm, sysext].forEach((method) => {
    function buildPackage(pkg) {
      if (method === sysext) {
        // Only /usr and /opt are merged. Ship configuration examples with the docs.
        for (const src of Object.keys(pkg.configFiles || {})) {
          pkg.documentation[src] = src.split("/").pop();
        }
        delete pkg.configFiles;
      }
      const artifact = method.build(pkg);
      if (method === sysext && artifact) {
        const releaseName = artifact.replace(/_sysext\.raw$/, ".raw");
        $`mv "${artifact}" "${releaseName}"`;
        return releaseName;
      }
      return artifact;
    }

    pkgs.push(
      buildPackage({
        name: "httpdebug",
        description: "HTTP protocol debugger",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        configFiles: {
          "cmd/httpdebug/httpdebug.hcl": "/etc/within.website/x/httpdebug.hcl",
        },

        build: ({ bin, systemd }) => {
          $`go build -o ${bin}/httpdebug -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/httpdebug`;
          file.install(
            "./cmd/httpdebug/httpdebug.service",
            `${systemd}/httpdebug.service`,
          );
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "ingressd",
        description: "ingress for my homelab",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        configFiles: {
          "cmd/ingressd/ingressd.hcl": "/etc/ingressd/ingressd.hcl",
        },

        build: ({ bin, systemd }) => {
          $`go build -o ${bin}/ingressd -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/ingressd`;
          file.install(
            "./cmd/ingressd/ingressd.service",
            `${systemd}/ingressd.service`,
          );
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "license",
        description: "software license generator",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        build: ({ bin }) => {
          $`go build -o ${bin}/license -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/license`;
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "quickserv",
        description: "Like python3 -m http.server but a single binary",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        build: ({ bin }) => {
          $`go build -o ${bin}/quickserv -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/quickserv`;
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "totpgen",
        description: "TOTP code generator",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        build: ({ bin }) => {
          $`go build -o ${bin}/totpgen -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/totpgen`;
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "relayd",
        description: "TLS termination and client fingerprinting",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        configFiles: {
          "cmd/relayd/relayd.hcl": "/etc/within.website/x/relayd.hcl",
        },

        build: ({ bin, systemd }) => {
          $`go build -o ${bin}/relayd -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/relayd`;
          file.install(
            "./cmd/relayd/relayd.service",
            `${systemd}/relayd.service`,
          );
        },
      }),
    );

    if (goarch == "amd64" || goarch == "arm64") {
      pkgs.push(
        buildPackage({
          name: "uploud",
          description: "Upload images to the cloud!",
          homepage: "https://within.website",
          license: "CC0",
          goarch,

          documentation: {
            LICENSE: "LICENSE",
          },

          build: ({ bin }) => {
            $`go build -o ${bin}/uploud -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/uploud`;
          },
        }),
      );
    }

    pkgs.push(
      buildPackage({
        name: "vmbully",
        description: "Run scripts against single-use Proxmox VMs",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
          "cmd/vmbully/README.md": "README.md",
        },

        build: ({ bin }) => {
          $`go build -o ${bin}/vmbully -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/vmbully`;
        },
      }),
    );

    pkgs.push(
      buildPackage({
        name: "x",
        description: "the universal x command",
        homepage: "https://within.website",
        license: "CC0",
        goarch,

        documentation: {
          LICENSE: "LICENSE",
        },

        build: ({ bin, systemd }) => {
          $`go build -o ${bin}/x -ldflags '-s -w -extldflags "-static" -X "within.website/x.Version=${git.tag()}"' ./cmd/x`;
        },
      }),
    );
  });
});

["fish-config", "home-automount-nas", "techaro-repo-unstable"].forEach(
  (dir) => {
    if (yeet.getenv("X_GPG_KEY_FILE")) {
      $`cd ./pkgs/${dir} && go tool yeet --package-dest-dir ../../var --gpg-key-file "$X_GPG_KEY_FILE" --gpg-key-id "$X_GPG_KEY_ID"`;
    } else {
      $`cd ./pkgs/${dir} && go tool yeet --package-dest-dir ../../var`;
    }
  },
);

pkgs
  .filter((pkg) => pkg.endsWith("rpm"))
  .forEach((pkg) => gitea.uploadPackage("xe", "x", "current", pkg));

if (yeet.getenv("X_GPG_SIGNING_KEY") || yeet.getenv("X_GPG_KEY_FILE")) {
  // Reserved for signing release artifacts.
}
