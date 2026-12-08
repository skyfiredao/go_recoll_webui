#!/usr/bin/env python3
import os
import unittest
from pathlib import Path
from urllib.parse import urlencode

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions as conditions
from selenium.webdriver.support.ui import WebDriverWait


class DraftnoteBrowserTest(unittest.TestCase):
    def test_workflow(self):
        options = webdriver.ChromeOptions()
        for argument in ("--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--window-size=1440,1000"):
            options.add_argument(argument)
        browser = webdriver.Chrome(options=options)
        self.addCleanup(browser.quit)
        wait = WebDriverWait(browser, 10)
        base = os.environ["BASE_URL"]
        first = os.environ["DRAFTNOTE_FIRST"]

        def save_config():
            form = browser.find_element(By.CSS_SELECTOR, 'form[action="/draftnote/config"]')
            previous_document = browser.execute_script('return performance.timeOrigin')
            expected = [browser.find_element(By.ID, name).get_property("value") for name in ("repo_url", "branch", "username")]
            form.find_element(By.TAG_NAME, "button").click()
            wait.until(lambda driver: driver.execute_script('''
                return performance.timeOrigin !== arguments[0] && document.readyState === 'complete'
                    && document.querySelector('#draftnote-config form')
                    && document.querySelector('#pin').value === '' && document.querySelector('#token').value === '';
            ''', previous_document))
            self.assertEqual([browser.find_element(By.ID, name).get_property("value") for name in ("repo_url", "branch", "username")], expected)

        browser.get(base + "/settings#draftnote-config")
        self.assertEqual(browser.find_element(By.ID, "token").get_property("value"), "")
        self.assertEqual(browser.find_element(By.ID, "pin").get_property("value"), "")
        self.assertNotIn("http-test-secret", browser.page_source)
        save_config()
        browser.get(base + "/draftnote")
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, '.sidebar summary[data-source="draftnote"]').get_attribute("aria-current"), "page")
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.header-nav a[href="/draftnote"]'))
        note_link = browser.find_element(By.CSS_SELECTOR, '.sidebar a[data-document="note-a"]')
        note_link.find_element(By.XPATH, './ancestor::details[1]/summary').click()
        note_link.click()
        wait.until(lambda driver: "正文" in driver.find_element(By.CSS_SELECTOR, ".wiki-body").text)
        browser.find_element(By.CSS_SELECTOR, '.breadcrumbs a[href^="/draftnote/history"]').click()
        revision = wait.until(conditions.element_to_be_clickable((By.CSS_SELECTOR, '#rev-list button[data-sha="' + first + '"]')))
        self.assertEqual(revision.get_attribute("title"), "plain revision")
        latest = browser.find_element(By.CSS_SELECTOR, '#rev-list button:not([data-sha="' + first + '"])')
        latest.click()
        wait.until(lambda driver: "- old body" in driver.find_element(By.ID, "rev-diff").text)
        diff = browser.find_element(By.ID, "rev-diff").text
        self.assertIn("- old body", diff)
        self.assertIn("+ first paragraph", diff)
        self.assertNotIn("yk39X/", diff)
        directory = os.environ.get("SCREENSHOT_DIR")
        if directory:
            Path(directory).mkdir(parents=True, exist_ok=True)
            browser.save_screenshot(str(Path(directory) / "draftnote-compare.png"))
        browser.get(base + "/draftnote/note?" + urlencode({"id": "note-a", "rev": first}))
        self.assertIn("old body", browser.find_element(By.CSS_SELECTOR, ".wiki-body").text)
        browser.set_window_size(390, 844)
        for path in ("/settings#draftnote-config", "/draftnote", "/draftnote/history?id=note-a", "/draftnote/compare?" + urlencode({"id": "note-a", "from": first})):
            browser.get(base + path)
            self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"), path)
        browser.get(base + "/settings#draftnote-config")
        browser.find_element(By.ID, "pin").send_keys("999999")
        save_config()
        browser.get(base + "/draftnote/note?id=note-a")
        self.assertIn("incorrect PIN", browser.find_element(By.CSS_SELECTOR, ".notice.error").text)
        self.assertNotIn("yk39X/", browser.page_source)
        browser.get(base + "/settings#draftnote-config")
        browser.find_element(By.ID, "pin").send_keys("012345")
        save_config()
        self.assertFalse(any(cookie["value"] in ("012345", "http-test-secret") for cookie in browser.get_cookies()))


if __name__ == "__main__":
    unittest.main(verbosity=2)
