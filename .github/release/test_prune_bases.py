# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

"""Exercise workload image retention without registry access."""

from prune_bases import expired


def test_only_old_unshared_indexes_expire() -> None:
    versions = [
        {
            "id": count,
            "metadata": {"container": {"tags": [f"v0.1.0-dev.{count}_abcdef0"]}},
        }
        for count in range(8, 21)
    ]
    versions[0]["metadata"]["container"]["tags"].append("stable")
    versions[1]["metadata"]["container"]["tags"].append("latest")
    versions.append({"id": 21, "metadata": {"container": {"tags": []}}})
    assert expired(versions[::-1]) == [10]
    assert not expired(versions[3:])


if __name__ == "__main__":
    test_only_old_unshared_indexes_expire()
