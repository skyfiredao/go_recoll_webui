import os
import unittest

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait


class ImportBrowserTest(unittest.TestCase):
    def test_paste_preview_and_confirm(self):
        options = webdriver.ChromeOptions()
        for value in ("--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--window-size=1440,1000"):
            options.add_argument(value)
        browser = webdriver.Chrome(options=options)
        self.addCleanup(browser.quit)
        wait = WebDriverWait(browser, 10)
        base = os.environ["BASE_URL"]

        def submit(form, selector):
            previous_document = browser.execute_script('return performance.timeOrigin')
            form.find_element(By.CSS_SELECTOR, 'button[type="submit"]').click()
            return wait.until(lambda driver: driver.execute_script('''
                if (performance.timeOrigin === arguments[0] || document.readyState !== 'complete') return null;
                return document.querySelector(arguments[1]);
            ''', previous_document, selector))

        def preview(text):
            field = browser.find_element(By.ID, "batch-words")
            field.clear()
            field.send_keys(text)
            form = field.find_element(By.XPATH, "..")
            panel = submit(form, '#import-preview')
            self.assertEqual(browser.find_element(By.ID, "batch-words").get_property("value"), text)
            return panel

        browser.get(base + "/dictionary")
        panel = preview("新词甲\n 浏览器新词一 \n浏览器新词一\n\n浏览器新词二")
        self.assertIn("新增 2", panel.text)
        self.assertIn("重复跳过 2", panel.text)
        self.assertNotIn("浏览器新词一", browser.find_element(By.CLASS_NAME, "lexicon-terms").text)
        form = browser.find_element(By.ID, "confirm-import")
        status = submit(form, '.lexicon-batch [role="status"]')
        self.assertIn("已导入 2 个新词条", status.text)
        terms = browser.find_element(By.CLASS_NAME, "lexicon-terms").text
        self.assertIn("浏览器新词一", terms)
        self.assertIn("浏览器新词二", terms)
        self.assertEqual(browser.find_element(By.ID, "batch-words").get_property("value"), "")
        panel = preview("新词甲\n浏览器新词一")
        self.assertIn("新增 0", panel.text)
        self.assertFalse(browser.find_elements(By.ID, "confirm-import"))
        panel = preview("安全新词\n" + "甲" * 257)
        self.assertIn("无效 1", panel.text)
        self.assertFalse(browser.find_elements(By.ID, "confirm-import"))
        self.assertNotIn("安全新词", browser.find_element(By.CLASS_NAME, "lexicon-terms").text)
        browser.find_element(By.XPATH, '//ul[@class="lexicon-terms"]//a[strong="浏览器新词一"]').click()
        browser.find_element(By.ID, "lexicon-aliases").send_keys("FilterAlias")
        form = browser.find_element(By.CSS_SELECTOR, "form.lexicon-edit")
        submit(form, '#lexicon-text')
        self.assertEqual(browser.find_element(By.ID, "lexicon-aliases").get_property("value"), "FilterAlias")
        editor = browser.find_element(By.ID, "lexicon-text")
        editor.clear()
        editor.send_keys("尚未保存的编辑")
        term_filter = browser.find_element(By.ID, "lexicon-term-search")

        def filter_terms(query):
            term_filter.send_keys(Keys.CONTROL, "a")
            term_filter.send_keys(Keys.BACKSPACE)
            term_filter.send_keys(query)
            return [item.find_element(By.TAG_NAME, "strong").text
                    for item in browser.find_elements(By.CSS_SELECTOR, ".lexicon-terms li")
                    if item.is_displayed()]

        self.assertEqual(filter_terms("  新词二  "), ["浏览器新词二"])
        self.assertEqual(filter_terms("filteralias"), ["浏览器新词一"])
        self.assertEqual(filter_terms("没有这个关键词"), [])
        self.assertTrue(browser.find_element(By.ID, "lexicon-term-empty").is_displayed())
        self.assertEqual(editor.get_property("value"), "尚未保存的编辑")
        term_filter.send_keys(Keys.CONTROL, "a")
        term_filter.send_keys(Keys.BACKSPACE)
        self.assertEqual(len([item for item in browser.find_elements(By.CSS_SELECTOR, ".lexicon-terms li")
                              if item.is_displayed()]), 4)
        self.assertFalse(browser.find_element(By.ID, "lexicon-term-empty").is_displayed())
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))


if __name__ == "__main__":
    unittest.main(verbosity=2)
