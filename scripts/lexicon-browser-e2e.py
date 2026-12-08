#!/usr/bin/env python3
import os
import unittest
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlparse

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support import expected_conditions as conditions
from selenium.webdriver.support.ui import Select, WebDriverWait


class LexiconBrowserTest(unittest.TestCase):
    def test_dictionary_links_and_editor(self):
        options = webdriver.ChromeOptions()
        for value in ("--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--window-size=1440,1000"):
            options.add_argument(value)
        browser = webdriver.Chrome(options=options)
        self.addCleanup(browser.quit)
        wait = WebDriverWait(browser, 10)
        base = os.environ["BASE_URL"]
        term_id = os.environ["LEXICON_TERM_ID"]

        def save(expected_error=False):
            form = browser.find_element(By.CSS_SELECTOR, 'form[action="/dictionary/save"]')
            previous_document = browser.execute_script('return performance.timeOrigin')
            expected = browser.execute_script('return [...new FormData(arguments[0])].filter(([name]) => name !== "id")', form)
            form.find_element(By.CSS_SELECTOR, 'button[type="submit"]').click()
            wait.until(lambda driver: driver.execute_script('''
                const [previous, expected, error] = arguments;
                const form = document.querySelector('form[action="/dictionary/save"]');
                if (performance.timeOrigin === previous || document.readyState !== 'complete' || !form) return false;
                if (location.pathname !== (error ? '/dictionary/save' : '/dictionary')) return false;
                if (Boolean(document.querySelector('[role="alert"]')) !== error) return false;
                if (!error && !form.elements.id.value) return false;
                return JSON.stringify([...new FormData(form)].filter(([name]) => name !== 'id')) === JSON.stringify(expected);
            ''', previous_document, expected, expected_error))

        browser.get(base + "/view?p=reader.html")
        original_url = browser.current_url
        trigger = browser.find_element(By.CSS_SELECTOR, 'button.wiki-link[data-term-id="' + term_id + '"]')
        self.assertTrue(trigger.find_elements(By.TAG_NAME, "strong"))
        trigger.click()
        wait.until(lambda driver: len(driver.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")) == 2)
        self.assertEqual(browser.current_url, original_url)
        candidates = browser.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")
        self.assertIn("a/桂枝汤.md", candidates[0].text)
        self.assertIn("b/002桂枝汤（《本经》）.html", candidates[1].text)
        browser.switch_to.active_element.send_keys(Keys.ESCAPE)
        self.assertFalse(browser.find_elements(By.CLASS_NAME, "wiki-link-popover"))
        trigger.click()
        wait.until(lambda driver: len(driver.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")) == 2)
        browser.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")[0].click()
        wait.until(lambda driver: parse_qs(urlparse(driver.current_url).query).get("p") == ["a/桂枝汤.md"])

        browser.get(base + "/preview?" + urlencode({"p": "reader.html", "q": "桂枝汤"}))
        preview_window = browser.current_window_handle
        preview_url = browser.current_url
        browser.find_element(By.CSS_SELECTOR, 'button.wiki-link[data-term-id="' + term_id + '"]').click()
        wait.until(lambda driver: len(driver.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")) == 2)
        candidate = browser.find_elements(By.CSS_SELECTOR, ".wiki-link-popover-list a")[1]
        self.assertEqual(candidate.get_attribute("target"), "_blank")
        candidate.click()
        wait.until(lambda driver: len(driver.window_handles) == 2)
        browser.switch_to.window(next(handle for handle in browser.window_handles if handle != preview_window))
        self.assertEqual(parse_qs(urlparse(browser.current_url).query).get("p"), ["b/002桂枝汤（《本经》）.html"])
        browser.close()
        browser.switch_to.window(preview_window)
        self.assertEqual(browser.current_url, preview_url)
        self.assertFalse(browser.find_elements(By.CLASS_NAME, "sidebar"))
        self.assertTrue(browser.find_element(By.ID, "hit-cur").text.isdecimal())

        browser.get(base + "/dictionary")
        browser.find_element(By.ID, "lexicon-text").send_keys("浏览器词条")
        browser.find_element(By.ID, "lexicon-aliases").send_keys("关联词")
        Select(browser.find_element(By.ID, "lexicon-mode")).select_by_value("manual")
        search = browser.find_element(By.ID, "lexicon-target-search")
        search.send_keys("a/桂枝汤.md")
        selected = browser.find_element(By.CSS_SELECTOR, 'input[name="targets"][value="a/桂枝汤.md"]')
        selected.click()
        search.clear()
        search.send_keys("不会匹配的路径")
        self.assertTrue(selected.is_selected())
        save()
        editor_url = browser.current_url
        created_id = parse_qs(urlparse(editor_url).query)["id"][0]
        browser.get(base + "/view?p=reader.html")
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, 'a.wiki-link[data-term-id="' + created_id + '"]').text, "关联词")
        browser.get(editor_url)
        aliases = browser.find_element(By.ID, "lexicon-aliases")
        aliases.clear()
        aliases.send_keys("桂枝方")
        save(expected_error=True)
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '[role="alert"]').is_displayed())
        browser.get(editor_url)
        self.assertEqual(browser.find_element(By.ID, "lexicon-aliases").get_property("value"), "关联词")
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, 'input[name="targets"][value="a/桂枝汤.md"]').is_selected())
        for width in (1440, 390):
            browser.set_window_size(width, 1000)
            self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
            directory = os.environ.get("SCREENSHOT_DIR")
            if directory:
                Path(directory).mkdir(parents=True, exist_ok=True)
                browser.save_screenshot(str(Path(directory) / ("dictionary-" + str(width) + ".png")))
        browser.find_element(By.CSS_SELECTOR, 'input[name="enabled"]').click()
        save()
        browser.get(base + "/view?p=reader.html")
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.wiki-link[data-term-id="' + created_id + '"]'))
        browser.get(editor_url)
        browser.find_element(By.CSS_SELECTOR, '.lexicon-delete button').click()
        wait.until(conditions.alert_is_present())
        browser.switch_to.alert.accept()
        wait.until(lambda driver: not parse_qs(urlparse(driver.current_url).query).get("id"))
        self.assertNotIn("浏览器词条", browser.find_element(By.CLASS_NAME, "lexicon-terms").text)
        browser.get(base + "/view?" + urlencode({"p": "a/桂枝汤.md"}))
        self.assertIn("正文", browser.find_element(By.CLASS_NAME, "wiki-body").text)


if __name__ == "__main__":
    unittest.main(verbosity=2)
