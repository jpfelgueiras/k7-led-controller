# Stage 11 evidence files

These files were collected from the Debian 13.8 VM at 192.168.1.240 on 2026-12-12 while validating runtime candidate 71bffdc4400a2fd7060f97be1631d573218cc884. No credentials, environment files, private keys, data directories, or container secrets are included.

The Trivy reports are the complete scanner JSON documents compressed with gzip. They each contain 57 HIGH findings and no CRITICAL findings. The build log records the OCI index and platform manifests. The image-scan target log records why the repository Make target did not consume the OCI tar.

| File | SHA-256 |
| --- | --- |
| image-build.log | 65d0af252b518399bbc7f6fd89ede0028dd21ddc8241b29de699741935f9fe31 |
| image-scan-target-failure.log | 0150feca8bb3f675126fd8fe338d84049ee5aa28533dc5c223946f838b9a7d7b |
| trivy-amd64.json.gz | d91182063a136e9863c63af94333471a2cd565c8c47d5e2dc82c442b4536e1c5 |
| trivy-arm64.json.gz | 44e33a0f76bc86771ecae4c183e90c10237f2e60510f34ee396fa00de7b44980 |
| make-check.log | 53e824c1d2f2c0ea1ffbab7f66ce8d694baa0b8453c922035a31a3cb44aa0ee5 |
| make-check-default-umask.log | 7dc07e47de8883e691563f66fd8c4dcaca5b9960ed704a7e4f3a9c1bf7965059 |
| make-test-race.log | 362381e3be2e8540ea0f95efaa742ac63f1e0b9944d17cacb99e8ba0bbb77f6d |
| race-app-targeted.log | e6dc4c08bd2a399183bf91dc9ac2632d314cca12ad2f67c5ae61c5190c034f75 |
| race-consumer-targeted.log | e85793981fe87fb9bb482677def2aa846d685688572cb8eb2a069785c2f6f197 |
| playwright-linux.log | e4647552ad42097c0dd36252cb57a785645f09d8b931825c0da29ee5e9b83288 |
| trusted-proxy-container.log | 690a8cf08e87ad4600870fe72c9ba5d0b3b845cd5e91a788cbcabf783c9eed18 |
| insecure-development-container.log | 1d2c4093501ab41b44938f913ac17a1a5130dcdf9eb47e74e8285610f85ff5e9 |
| restored-container.log | 67cb57ec6bb668f67a2a2519df15739b90f1dbc17d170a9cf130932c6f1e3501 |

The Linux make check log is green. The default-umask log and race-test logs retain failed observations; they are not represented as passes.
