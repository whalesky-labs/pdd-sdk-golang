import unittest
from unittest.mock import patch

import release_changelog as log


def document(pending):
    return f"# 变更记录\n\n## [Unreleased]\n\n{pending}\n\n## {log.INDEX}\n"


class ChangelogTests(unittest.TestCase):
    def test_requires_new_summary_per_commit(self):
        original = document("### 新增\n\n- 支持查询订单。")
        with self.assertRaisesRegex(ValueError, "abc123"):
            log.check_change(original, original, "abc123")
        log.check_change(original, document("### 新增\n\n- 支持按日期查询订单。"), "abc123")

    def test_rejects_malformed_notes(self):
        for body in ["", "### 新增", "- 缺少分类", "### 其他\n- 内容",
                     "### 修复\n- 重复\n- 重复", "### 变更\n- 内容\n### 变更\n- 另一条"]:
            with self.subTest(body=body), self.assertRaises(ValueError):
                log.notes(document(body), "v0.2.0")

    def test_sync_only_consumes_published_entries(self):
        released = "### 新增\n\n- 提供批量查询。"
        pending = "### 修复\n\n- 保留订单号前导零。"
        release = log.Release("2026-12-24T23:59:00Z", "v0.2.0", "a" * 40, released)
        with patch.object(log, "command", return_value=document(released)):
            result = log.archive(document(released + "\n\n" + pending), [release])
        self.assertEqual(log.notes(result, "v0.2.0"), released)
        self.assertEqual(log.notes(result, "v0.2.1-rc.1"), pending)
        self.assertIn("## [v0.2.0] - 2026-12-24", result)
        self.assertIn("/commit/" + release.sha, result)
        self.assertEqual(log.archive(result, [release]), result)
        with self.assertRaises(ValueError):
            log.archive(result, [])
        with self.assertRaises(ValueError):
            log.check(result.replace(pending, released))

    def test_rejects_different_release_body(self):
        release = log.Release("2026-12-24T12:00:00Z", "v0.2.0", "b" * 40, "### 新增\n\n- 内容 A")
        source = document("### 新增\n\n- 内容 B")
        with patch.object(log, "command", return_value=source), self.assertRaises(ValueError):
            log.archive(source, [release])
