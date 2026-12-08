#!/usr/bin/env python3
import os
import unittest
from pathlib import Path
from urllib.parse import parse_qs, urlencode, urlsplit

from selenium import webdriver
from selenium.webdriver.common.action_chains import ActionChains
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import Select, WebDriverWait


class WikiBrowserTest(unittest.TestCase):
    def setUp(self):
        options = webdriver.ChromeOptions()
        for argument in ("--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--window-size=1440,1000"):
            options.add_argument(argument)
        self.browser = webdriver.Chrome(options=options)
        self.addCleanup(self.browser.quit)
        self.base = os.environ.get("BASE_URL", "http://127.0.0.1:8080")
        self.wait = WebDriverWait(self.browser, 10)

    def screenshot(self, name):
        directory = os.environ.get("SCREENSHOT_DIR")
        if directory:
            Path(directory).mkdir(parents=True, exist_ok=True)
            self.browser.save_screenshot(str(Path(directory) / name))

    def test_navigation(self):
        browser = self.browser
        browser.get(self.base + "/browse")
        branch = browser.find_element(By.CSS_SELECTOR, '[data-nav-tree="files"] details')
        branch.find_element(By.TAG_NAME, "summary").click()
        links = branch.find_elements(By.CSS_SELECTOR, 'a[href^="/view?"]')
        link = links[min(80, len(links) - 1)]
        expected = link.get_attribute("href")
        link.click()
        self.wait.until(lambda driver: driver.current_url == expected)
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, ".site-header input[name=q]").is_displayed())
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '[data-nav-tree="files"] details').get_property("open"))
        selected = browser.find_element(By.CSS_SELECTOR, '.tree a[aria-current="page"]')
        self.assertEqual(selected.get_attribute("href"), expected)
        sidebar = browser.find_element(By.CSS_SELECTOR, ".sidebar")
        scroll = sidebar.get_property("scrollTop")
        if len(links) > 80:
            self.assertGreater(scroll, 0)
        browser.refresh()
        self.wait.until(lambda driver: driver.find_element(By.CSS_SELECTOR, '.tree a[aria-current="page"]'))
        restored = browser.find_element(By.CSS_SELECTOR, ".sidebar").get_property("scrollTop")
        self.assertLess(abs(restored - scroll), 30)
        browser.execute_script("sessionStorage.clear()")
        browser.refresh()
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '[data-nav-tree="files"] details').get_property("open"))
        self.screenshot("reading-desktop.png")

    def test_search_title_replaces_reading_action(self):
        browser = self.browser
        browser.get(self.base + "/search?" + urlencode({"q": "桂枝汤"}))
        results = browser.find_elements(By.CSS_SELECTOR, ".result")
        self.assertTrue(results)
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.result .actions a[href^="/view?"]'))
        self.assertFalse(browser.find_elements(By.LINK_TEXT, "阅读"))
        title = results[0].find_element(By.CSS_SELECTOR, '.title a[href^="/view?"]')
        self.assertTrue(results[0].find_element(By.LINK_TEXT, "高亮预览").is_displayed())
        expected = title.get_attribute("href")
        title.click()
        self.wait.until(lambda driver: driver.current_url == expected)
        self.assertTrue(browser.find_element(By.CLASS_NAME, "wiki-body").is_displayed())

    def test_search_results_separate_summary_from_actions(self):
        browser = self.browser
        for width in (1440, 1024, 390):
            browser.set_window_size(width, 1000)
            browser.get(self.base + "/search?" + urlencode({"q": "桂枝汤"}))
            results = browser.find_elements(By.CSS_SELECTOR, ".result")
            self.assertTrue(results)
            for result in results[:10]:
                title = result.find_element(By.CLASS_NAME, "title")
                abstract = result.find_element(By.CSS_SELECTOR, ':scope > .abstract')
                details = result.find_element(By.CLASS_NAME, "actions")
                source = details.find_element(By.CSS_SELECTOR, '.result-source')
                preview = details.find_element(By.LINK_TEXT, '高亮预览')
                title_bottom, abstract_top, abstract_bottom, actions_top = browser.execute_script('const [t,a,d]=arguments[0].map(e=>e.getBoundingClientRect());return [t.bottom,a.top,a.bottom,d.top]', [title, abstract, details])
                self.assertGreaterEqual(abstract_top, title_bottom)
                self.assertGreaterEqual(actions_top, abstract_bottom)
                self.assertFalse(details.find_elements(By.CSS_SELECTOR, '.abstract'))
                self.assertFalse(abstract.find_elements(By.TAG_NAME, 'mark'))
                self.assertFalse(abstract.find_elements(By.TAG_NAME, 'script'))
                self.assertFalse(abstract.find_elements(By.TAG_NAME, 'style'))
                expected = os.environ.get('SEARCH_LAYOUT_EXPECTED_SUMMARY')
                if expected:
                    self.assertEqual(abstract.get_property('textContent'), expected)
                    self.assertEqual(len(expected), 100)
                white_space, overflow, line_height = browser.execute_script('const s=getComputedStyle(arguments[0]);return [s.whiteSpace,s.overflow,parseFloat(s.lineHeight)]', abstract)
                self.assertEqual(white_space, 'nowrap')
                self.assertEqual(overflow, 'hidden')
                self.assertLessEqual(abstract.rect['height'], line_height + 1)
                source_center, preview_center = browser.execute_script('return arguments[0].map(e=>{const r=e.getBoundingClientRect();return r.top+r.height/2})', [source, preview])
                self.assertAlmostEqual(source_center, preview_center, delta=1)
                self.assertNotIn('text/html', details.text)
                self.assertNotIn('2023', details.text)
                self.assertTrue(preview.is_displayed())
                self.assertTrue(title.find_element(By.TAG_NAME, 'a').is_displayed())
            self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))

    def test_date_filters(self):
        browser = self.browser
        browser.get(self.base + "/")
        for name in ("after", "before"):
            field = browser.find_element(By.NAME, name)
            self.assertEqual(field.get_attribute("type"), "date")
            field.send_keys("01", "01", "2020")
            self.assertEqual(field.get_property("value"), "2020-01-01")
        search = browser.find_element(By.CSS_SELECTOR, "main #wiki-search input[name=q]")
        search.send_keys("桂枝汤", Keys.ENTER)
        self.wait.until(lambda driver: "/search?" in driver.current_url)
        for name in ("after", "before"):
            self.assertEqual(browser.find_element(By.NAME, name).get_property("value"), "2020-01-01")
        self.assertEqual(browser.find_element(By.NAME, "q").get_property("value"), "桂枝汤")
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, ".site-header input[name=q]"))
        form = browser.find_element(By.CSS_SELECTOR, "main #wiki-search")
        self.assertEqual(len(form.find_elements(By.CSS_SELECTOR, '[name="q"], [name="dir"], [name="sort"], [name="after"], [name="before"], [name="desc"]')), 6)
        search = form.find_element(By.NAME, "q")
        search.send_keys(Keys.CONTROL, "a")
        search.send_keys("甘草", Keys.ENTER)
        self.wait.until(lambda driver: driver.find_element(By.NAME, "q").get_property("value") == "甘草" and "%E7%94%98%E8%8D%89" in driver.current_url)
        for name in ("after", "before"):
            self.assertEqual(browser.find_element(By.NAME, name).get_property("value"), "2020-01-01")

    def test_wiki_layout(self):
        browser = self.browser
        browser.get(self.base + "/")
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, ".site-header input[name=q]"))
        form = browser.find_element(By.CSS_SELECTOR, "main #wiki-search")
        self.assertTrue(form.find_element(By.NAME, "q").is_displayed())
        self.assertTrue(form.find_element(By.CSS_SELECTOR, ".filters").is_displayed())
        self.assertEqual(len(browser.find_elements(By.NAME, "q")), 1)
        self.assertNotIn("从一篇文档开始", browser.find_element(By.TAG_NAME, "main").text)
        sidebar = browser.find_element(By.CSS_SELECTOR, ".sidebar")
        self.assertEqual(browser.execute_script("return getComputedStyle(arguments[0]).overflowY", sidebar), "auto")
        self.screenshot("home-desktop.png")
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= window.innerWidth"))
        self.assertTrue(form.find_element(By.NAME, "q").is_displayed())
        self.screenshot("home-mobile.png")

    def test_compact_search_above_instant_filters(self):
        browser = self.browser
        for path in ("/", "/search?" + urlencode({"q": "桂枝汤"})):
            browser.get(self.base + path)
            for width in (1440, 1280, 1024, 900, 390):
                browser.set_window_size(width, 1000)
                filters = browser.find_element(By.CSS_SELECTOR, "#wiki-search .filters")
                row = browser.find_element(By.CSS_SELECTOR, "#wiki-search .search-query")
                panel = browser.find_element(By.ID, "wiki-search")
                field = row.find_element(By.NAME, "q")
                button = row.find_element(By.TAG_NAME, "button")
                self.assertGreaterEqual(filters.rect["y"], row.rect["y"] + row.rect["height"])
                self.assertLessEqual(abs(row.rect["x"] - filters.rect["x"]), 1)
                self.assertLessEqual(abs(row.rect["width"] - filters.rect["width"]), 1)
                self.assertEqual(row.find_element(By.XPATH, ".."), panel)
                self.assertEqual(filters.find_element(By.XPATH, ".."), panel)
                self.assertNotEqual(browser.execute_script("return getComputedStyle(arguments[0]).backgroundColor", panel), "rgba(0, 0, 0, 0)")
                self.assertGreaterEqual(button.rect["width"], 90)
                self.assertEqual(field.rect["height"], 36)
                self.assertEqual(button.rect["height"], 36)
                self.assertEqual(browser.execute_script("return getComputedStyle(arguments[0]).backgroundColor", field), "rgb(255, 255, 255)")
                self.assertNotEqual(browser.execute_script("return getComputedStyle(arguments[0]).backgroundColor", field), browser.execute_script("return getComputedStyle(arguments[0]).backgroundColor", panel))
                controls = filters.find_elements(By.CSS_SELECTOR, 'select, input[type="date"]')
                self.assertEqual([control.rect["height"] for control in controls], [32, 32, 32, 32])
                if width >= 1024:
                    bottoms = [control.rect["y"] + control.rect["height"] for control in controls]
                    descending = filters.find_element(By.CSS_SELECTOR, ".checkbox-label")
                    reset = filters.find_element(By.LINK_TEXT, "重置")
                    bottoms.extend([descending.rect["y"] + descending.rect["height"], reset.rect["y"] + reset.rect["height"]])
                    self.assertLessEqual(max(bottoms) - min(bottoms), 1)
                    self.assertLessEqual(panel.rect["height"], 140)
                self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
        browser.set_window_size(1440, 1000)

        def wait_filter(name, value):
            self.wait.until(lambda driver: parse_qs(urlsplit(driver.current_url).query).get(name) == [value])
            self.wait.until(lambda driver: driver.find_element(By.NAME, name).get_property("value") == value)
            self.assertEqual(browser.find_element(By.NAME, "q").get_property("value"), "桂枝汤")

        Select(browser.find_element(By.NAME, "sort")).select_by_value("mtime")
        wait_filter("sort", "mtime")
        browser.find_element(By.NAME, "desc").click()
        wait_filter("desc", "1")
        directory = Select(browser.find_element(By.NAME, "dir"))
        chosen = next(option.get_attribute("value") for option in directory.options if option.get_attribute("value"))
        directory.select_by_value(chosen)
        wait_filter("dir", chosen)
        for name in ("after", "before"):
            field = browser.find_element(By.NAME, name)
            field.send_keys("01", "01", "2020", Keys.TAB)
            wait_filter(name, "2020-01-01")
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, ".search-query button").is_displayed())
        browser.get(self.base + "/")
        Select(browser.find_element(By.NAME, "sort")).select_by_value("mtime")
        self.assertEqual(browser.current_url, self.base + "/")
        self.assertEqual(browser.find_element(By.NAME, "sort").get_property("value"), "mtime")
        browser.find_element(By.NAME, "q").send_keys("桂枝汤", Keys.ENTER)
        wait_filter("sort", "mtime")

    def test_settings_compact_responsive_form(self):
        browser = self.browser
        browser.get(self.base + "/settings")
        self.assertEqual(
            [(link.get_attribute("pathname"), link.text) for link in browser.find_elements(By.CSS_SELECTOR, ".header-nav a")],
            [("/", "正式文档"), ("/dictionary", "关键字词典"), ("/settings", "设置")],
        )
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, '.header-nav a[aria-current="page"]').text, "设置")
        page = browser.find_element(By.CSS_SELECTOR, ".settings-page")
        self.assertLessEqual(page.rect["width"], 960)
        self.assertFalse(page.find_elements(By.TAG_NAME, "table"))
        for section in ("search-preferences", "reading-display", "advanced-settings"):
            self.assertTrue(browser.find_element(By.ID, section).is_displayed())
            self.assertTrue(browser.find_element(By.CSS_SELECTOR, '.settings-nav a[href="#' + section + '"]').is_displayed())
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '.settings-nav a[href="#draftnote-config"]').is_displayed())
        self.assertFalse(browser.find_elements(By.ID, "lexicon-config"))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.settings-nav a[href="#lexicon-config"]'))
        for width, height, screenshot in ((1440, 1000, "settings-desktop.png"), (390, 844, "settings-mobile.png")):
            browser.set_window_size(width, height)
            for section in page.find_elements(By.CLASS_NAME, "settings-section"):
                self.assertLessEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).paddingTop)", section)), 16)
                self.assertLessEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).marginBottom)", section)), 12)
            for grid in page.find_elements(By.CLASS_NAME, "settings-grid"):
                self.assertLessEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).rowGap)", grid)), 12)
            for text in page.find_elements(By.CSS_SELECTOR, ".meta, .source-status, .settings-nav a"):
                self.assertGreaterEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).fontSize)", text)), 14)
            for label in page.find_elements(By.CSS_SELECTOR, ".setting-field > label"):
                self.assertGreaterEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).fontSize)", label)), 15)
            for control in page.find_elements(By.CSS_SELECTOR, 'input:not([type="checkbox"]):not([type="hidden"]), select, button'):
                self.assertEqual(control.rect["height"], 36)
                self.assertGreaterEqual(float(browser.execute_script("return parseFloat(getComputedStyle(arguments[0]).fontSize)", control)), 15)
            button = page.find_element(By.CSS_SELECTOR, '.settings-actions button.primary')
            ActionChains(browser).move_to_element(button).perform()
            self.assertEqual(browser.execute_script("var s=getComputedStyle(arguments[0]);return [s.backgroundColor,s.color]", button), ["rgb(28, 72, 153)", "rgb(255, 255, 255)"])
            numeric = page.find_elements(By.CSS_SELECTOR, 'form[action="/set"] input[type="number"]')
            self.assertEqual(len(numeric), 5)
            for field in numeric:
                label = browser.find_element(By.CSS_SELECTOR, 'label[for="' + field.get_attribute("id") + '"]')
                self.assertLessEqual(field.rect["width"], 180)
                self.assertGreaterEqual(field.rect["width"], 100)
                self.assertLessEqual(abs(field.rect["x"] - label.rect["x"]), 4)
                self.assertLessEqual(abs(field.rect["y"] - label.rect["y"] - label.rect["height"]), 12)
            for field in page.find_elements(By.CSS_SELECTOR, 'input[type="text"]'):
                self.assertLessEqual(field.rect["width"], 560)
            self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= window.innerWidth"))
            self.screenshot(screenshot)

    def test_highlight_preview_opens_rendered_page_in_new_tab(self):
        browser = self.browser
        browser.get(self.base + "/search?" + urlencode({"q": "桂枝汤"}))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, 'a[href="#ZgotmplZ"]'))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.actions a[href^="/download?"]'))
        self.assertFalse(browser.find_elements(By.LINK_TEXT, "外部打开"))
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, ".sidebar").is_displayed())
        self.screenshot("search-desktop.png")
        search_window = browser.current_window_handle
        search_url = browser.current_url
        search_results = browser.find_element(By.CSS_SELECTOR, ".result").text
        preview = browser.find_element(By.CSS_SELECTOR, '.actions a[href^="/preview?"]')
        preview.click()
        self.wait.until(lambda driver: len(driver.window_handles) == 2)
        browser.switch_to.window(next(handle for handle in browser.window_handles if handle != search_window))
        body = self.wait.until(lambda driver: driver.find_element(By.ID, "preview-body"))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, ".site-header, .sidebar, .global-search, .header-nav, .read-link, .toolbar, .breadcrumbs"))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, 'a[href^="/view"], a[href^="/jnote"], a[href^="/browse"], a[href^="/settings"]'))
        self.assertNotIn("</p>", body.text)
        self.assertNotIn("font-family", body.text)
        self.assertTrue(body.find_elements(By.TAG_NAME, "p"))
        marks = body.find_elements(By.CSS_SELECTOR, "mark[data-idx]")
        self.assertGreater(len(marks), 0)
        if len(marks) > 1:
            browser.find_element(By.ID, "hit-next").click()
            self.assertEqual(browser.find_element(By.ID, "hit-cur").text, "2")
            browser.find_element(By.ID, "hit-prev").click()
            self.assertEqual(browser.find_element(By.ID, "hit-cur").text, "1")
        self.screenshot("preview-desktop.png")
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= window.innerWidth"))
        self.screenshot("preview-mobile.png")
        browser.switch_to.window(search_window)
        self.assertEqual(browser.current_url, search_url)
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, ".result").text, search_results)
        self.assertEqual(browser.find_element(By.NAME, "q").get_property("value"), "桂枝汤")

    def test_draftnote_is_part_of_document_sidebar(self):
        browser = self.browser
        browser.get(self.base + "/")
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.header-nav a[href="/draftnote"]'))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree="files"] [data-tag], [data-nav-tree="files"] a[href^="/draftnote/note?"]'))
        original_main = browser.find_element(By.CSS_SELECTOR, '.main').get_attribute('innerHTML')
        source = browser.find_element(By.CSS_SELECTOR, '.sidebar summary[data-source="draftnote"]')
        source.click()
        self.wait.until(lambda driver: not driver.find_element(By.CSS_SELECTOR, '[data-nav-tree="draftnote"]').get_attribute('data-draftnote-load'))
        self.assertEqual(browser.current_url, self.base + '/')
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, '.main').get_attribute('innerHTML'), original_main)
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '[data-nav-tree="files"]').is_displayed())
        all_notes = browser.find_element(By.CSS_SELECTOR, 'details[data-path="all"]')
        all_notes.find_element(By.CSS_SELECTOR, ':scope > summary').click()
        notes = all_notes.find_elements(By.CSS_SELECTOR, 'a[data-document]')
        if notes:
            expected = notes[0].get_attribute('href')
            notes[0].click()
            self.wait.until(lambda driver: driver.current_url == expected)
            selected = browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree="draftnote"] a[aria-current="page"]')
            self.assertEqual(len(selected), 1)
            self.assertEqual(selected[0].find_element(By.XPATH, 'ancestor::details[1]').get_attribute('data-path'), 'all')
        else:
            browser.get(self.base + '/draftnote')
        self.assertTrue(browser.find_element(By.CLASS_NAME, "sidebar").is_displayed())
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, '.sidebar summary[data-source="draftnote"]').get_attribute("aria-current"), "page")
        self.assertTrue(browser.find_element(By.CSS_SELECTOR, '[data-nav-tree="files"]').is_displayed())
        root = browser.find_element(By.CSS_SELECTOR, 'details[data-path="draftnote"]')
        self.assertTrue(root.get_property("open"))
        self.assertEqual(len(root.find_elements(By.CSS_SELECTOR, 'details[data-path]')), len(browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree="draftnote"] details[data-path]')) - 1)
        root.find_element(By.CSS_SELECTOR, ':scope > summary').click()
        self.assertFalse(root.get_property("open"))
        self.assertFalse(browser.execute_script("return arguments[0].checkVisibility()", browser.find_element(By.CSS_SELECTOR, 'details[data-path="all"] > summary')))
        root.find_element(By.CSS_SELECTOR, ':scope > summary').click()
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
        self.screenshot("draftnote-sidebar-mobile.png")

    def test_draftnote_uses_document_content_alignment(self):
        browser = self.browser
        for width in (1440, 1024, 390):
            browser.set_window_size(width, 1000)
            browser.get(self.base + "/")
            reference = browser.find_element(By.CSS_SELECTOR, ".layout > .main").rect
            reference_viewport = browser.execute_script("return document.documentElement.clientWidth")
            for path in ("/draftnote", "/draftnote/note?id=layout-check", "/draftnote/history?id=layout-check", "/draftnote/compare?id=layout-check"):
                browser.get(self.base + path)
                content = browser.find_element(By.CSS_SELECTOR, ".layout > .draftnote-page").rect
                viewport = browser.execute_script("return document.documentElement.clientWidth")
                self.assertLessEqual(abs(content["x"] - reference["x"]), 1, (width, path))
                self.assertLessEqual(abs(content["width"] - reference["width"] - (viewport - reference_viewport)), 1, (width, path))
                self.assertTrue(browser.find_element(By.CSS_SELECTOR, ".sidebar").is_displayed())
                self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))

    def test_header_search_matches_page_search_style(self):
        browser = self.browser

        def style(element):
            return browser.execute_script("var s=getComputedStyle(arguments[0]);return [s.height,s.backgroundColor,s.color,s.borderColor,s.borderRadius,s.padding,s.fontSize]", element)

        for width in (1440, 390):
            browser.set_window_size(width, 1000)
            browser.get(self.base + "/")
            document_url = browser.find_element(By.CSS_SELECTOR, '.tree a[data-document]').get_attribute("href")
            field = browser.find_element(By.CSS_SELECTOR, ".search-query input")
            button = browser.find_element(By.CSS_SELECTOR, ".search-query button")
            expected_field, expected_button = style(field), style(button)
            ActionChains(browser).move_to_element(button).perform()
            self.assertEqual(style(button)[1:3], ["rgb(28, 72, 153)", "rgb(255, 255, 255)"])
            for path in ("/draftnote", "/dictionary", "/settings", document_url):
                browser.get(path if path.startswith("http") else self.base + path)
                field = browser.find_element(By.CSS_SELECTOR, ".global-search input")
                button = browser.find_element(By.CSS_SELECTOR, ".global-search button")
                ActionChains(browser).move_to_element(field).perform()
                self.assertEqual(style(field), expected_field, (width, path))
                self.assertEqual(style(button), expected_button, (width, path))
                self.assertGreaterEqual(button.rect["width"], 96)
                ActionChains(browser).move_to_element(button).perform()
                self.assertEqual(style(button)[1:3], ["rgb(28, 72, 153)", "rgb(255, 255, 255)"])
                self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
        field.send_keys("桂枝汤")
        button.click()
        self.wait.until(lambda driver: "/search?" in driver.current_url)
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, ".search-query input").get_property("value"), "桂枝汤")

    def test_draftnote_error_is_separate_compact_line(self):
        browser = self.browser
        for width in (1440, 390):
            browser.set_window_size(width, 1000)
            for path in ("/settings", "/draftnote"):
                browser.get(self.base + path)
                label = browser.find_element(By.CLASS_NAME, "source-status-label")
                errors = browser.find_elements(By.CLASS_NAME, "source-error")
                if not errors:
                    self.assertNotIn("同步失败", label.text)
                    continue
                self.assertEqual(len(errors), 1)
                error = errors[0]
                self.assertEqual(browser.find_element(By.TAG_NAME, "body").text.count(error.text), 1)
                self.assertGreaterEqual(error.rect["y"], label.rect["y"] + label.rect["height"])
                self.assertLessEqual(error.rect["height"], 26)
                self.assertEqual(browser.execute_script("var s=getComputedStyle(arguments[0]);return [s.paddingTop,s.paddingBottom,s.borderTopWidth,s.fontSize]", error), ["0px", "0px", "0px", browser.execute_script("return getComputedStyle(arguments[0]).fontSize", label)])
                self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))

    def test_dictionary_has_independent_header_entry(self):
        browser = self.browser
        browser.get(self.base + "/")
        browser.find_element(By.CSS_SELECTOR, '.header-nav a[href="/dictionary"]').click()
        self.wait.until(lambda driver: driver.current_url == self.base + "/dictionary")
        self.assertEqual(browser.find_element(By.TAG_NAME, "h1").text, "关键字词典")
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, '.header-nav a[aria-current="page"]').get_attribute("pathname"), "/dictionary")

    def test_no_redundant_directory_or_settings_entries(self):
        browser = self.browser
        for path in ("/", "/browse", "/search?" + urlencode({"q": "桂枝汤"}), "/draftnote"):
            browser.get(self.base + path)
            self.assertNotIn("打开目录", browser.find_element(By.TAG_NAME, "body").text)
            settings = browser.find_elements(By.CSS_SELECTOR, 'a[href^="/settings"]')
            self.assertEqual(len(settings), 1, path)
            self.assertEqual(settings[0].find_element(By.XPATH, "..").get_attribute("class"), "header-nav")

    def test_directory_navigation_only_moves_sidebar(self):
        browser = self.browser
        browser.get(self.base + "/view?" + urlencode({"p": "名家医案/002 桂枝汤.html"}))
        original_url = browser.current_url
        original_body = browser.find_element(By.CLASS_NAME, "wiki-body").get_attribute("innerHTML")
        sidebar = browser.find_element(By.CLASS_NAME, "sidebar")
        browser.execute_script("arguments[0].scrollTop = arguments[0].scrollHeight", sidebar)
        browser.find_element(By.XPATH, "//*[self::a or self::button][normalize-space(.)='上级目录']").click()
        self.assertEqual(browser.current_url, original_url)
        folder = self.wait.until(lambda driver: driver.find_element(By.CSS_SELECTOR, '.tree details[data-path="名家医案"] > summary.directory-current'))
        self.assertTrue(folder.is_displayed())
        self.assertLess(sidebar.get_property("scrollTop"), 200)
        self.assertEqual(browser.find_element(By.CLASS_NAME, "wiki-body").get_attribute("innerHTML"), original_body)
        browser.find_element(By.CSS_SELECTOR, '.toolbar [data-directory=""]').click()
        self.assertEqual(browser.current_url, original_url)
        self.assertEqual(sidebar.get_property("scrollTop"), 0)
        self.assertEqual(browser.find_element(By.CLASS_NAME, "wiki-body").get_attribute("innerHTML"), original_body)
        browser.get(self.base + "/")
        self.assertNotIn("浏览全部文档", browser.find_element(By.TAG_NAME, "body").text)

    def test_preview_floating_controls_and_position_rail(self):
        browser = self.browser
        browser.get(self.base + "/preview?" + urlencode({"p": "名家医案/522 桂枝附子汤去桂枝加白术汤.html", "q": "桂枝"}))
        toolbar = browser.find_element(By.CLASS_NAME, "hitnav")
        self.assertEqual(browser.execute_script("return getComputedStyle(arguments[0]).position", toolbar), "fixed")
        self.assertGreater(toolbar.rect["x"], browser.execute_script("return innerWidth / 2"))
        rail = browser.find_element(By.ID, "find-scrollbar")
        marks = browser.find_elements(By.CSS_SELECTOR, "#preview-body mark[data-idx]")
        self.assertGreater(len(marks), 1)
        self.wait.until(lambda driver: len(driver.find_elements(By.CSS_SELECTOR, "#find-scrollbar .find-tick")) == len(marks))
        ticks = rail.find_elements(By.CLASS_NAME, "find-tick")
        self.assertEqual(len(ticks), len(marks))
        ticks[-1].click()
        self.assertEqual(browser.find_element(By.ID, "hit-cur").text, str(len(marks)))
        self.wait.until(lambda driver: driver.execute_script("return scrollY > 0"))
        self.assertLess(browser.execute_script("return arguments[0].getBoundingClientRect().top", toolbar), 25)
        self.assertEqual(browser.find_element(By.CSS_SELECTOR, "#find-scrollbar .find-tick.current").get_attribute("aria-current"), "true")
        browser.find_element(By.ID, "hit-prev").click()
        self.assertEqual(browser.find_element(By.ID, "hit-cur").text, str(len(marks) - 1))
        self.screenshot("preview-position-rail.png")
        browser.set_window_size(390, 844)
        self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
        self.assertTrue(browser.execute_script("return arguments[0].getBoundingClientRect().right <= document.documentElement.clientWidth", rail))
        self.screenshot("preview-position-rail-mobile.png")
        browser.get(self.base + "/preview?" + urlencode({"p": "名家医案/522 桂枝附子汤去桂枝加白术汤.html", "q": "absentpreviewuniquemarker"}))
        self.assertEqual(browser.find_element(By.ID, "hit-cur").text, "0")
        self.assertFalse(browser.find_element(By.ID, "find-scrollbar").is_displayed())

    def test_preview_controls_follow_article_width(self):
        browser = self.browser
        for query in ("桂枝", "absentpreviewuniquemarker"):
            browser.get(self.base + "/preview?" + urlencode({"p": "名家医案/522 桂枝附子汤去桂枝加白术汤.html", "q": query}))
            for width in (1920, 1440, 980, 390):
                browser.set_window_size(width, 1000)
                for scroll in (0, 100000):
                    browser.execute_script("window.scrollTo(0, arguments[0])", scroll)
                    geometry = browser.execute_script("""
                      var article = document.querySelector('.preview-page > main').getBoundingClientRect();
                      var controls = document.querySelector('.hitnav').getBoundingClientRect();
                      var rail = document.getElementById('find-scrollbar').getBoundingClientRect();
                      return {left: article.left, right: article.right,
                        controlsLeft: controls.left, controlsRight: controls.right,
                        railRight: rail.right};
                    """)
                    self.assertGreaterEqual(geometry["controlsLeft"], geometry["left"] - 1, (width, geometry))
                    self.assertGreaterEqual(geometry["right"] - geometry["controlsRight"], -1, (width, geometry))
                    self.assertLessEqual(geometry["right"] - geometry["controlsRight"], 32, (width, geometry))
                    if query == "桂枝":
                        self.assertGreaterEqual(geometry["right"] - geometry["railRight"], -1, (width, geometry))
                        self.assertLessEqual(geometry["right"] - geometry["railRight"], 8, (width, geometry))
                self.assertTrue(browser.execute_script("return document.documentElement.scrollWidth <= innerWidth"))
                if query == "桂枝":
                    self.screenshot("preview-article-alignment-" + str(width) + ".png")


if __name__ == "__main__":
    unittest.main(verbosity=2)
