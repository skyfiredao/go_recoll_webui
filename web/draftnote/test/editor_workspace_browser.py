"""Isolated editor interactions and compact reading layout, without saving."""
import os
import unittest

from selenium import webdriver
from selenium.webdriver.common.action_chains import ActionChains
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait
from selenium.webdriver.support import expected_conditions as conditions
from selenium.webdriver.support.color import Color


class EditorWorkspaceTest(unittest.TestCase):
    def setUp(self):
        options = webdriver.ChromeOptions()
        for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,900']:
            options.add_argument(arg)
        self.browser = webdriver.Chrome(options=options)
        self.addCleanup(self.browser.quit)
        self.wait = WebDriverWait(self.browser, 20)
        self.base = os.environ['BASE_URL']

    def get(self, selector):
        return self.browser.find_element(By.CSS_SELECTOR, selector)

    def edit(self, note='diagram'):
        self.browser.get(self.base + '/draftnote/edit?id=' + note)
        self.wait.until(lambda _: self.browser.find_elements(By.CSS_SELECTOR, '#draftnote-editor .cm-content'))

    def test_sidebar_collapses_to_rail_and_preserves_navigation(self):
        browser = self.browser
        path = '/view?p=published/read-only.md'
        browser.get(self.base + path)
        toggle = self.wait.until(lambda _: self.get('[data-sidebar-toggle]').is_displayed() and self.get('[data-sidebar-toggle]'))
        self.assertEqual(toggle.get_attribute('aria-expanded'), 'true')
        sidebar = self.get('.sidebar')
        self.assertTrue(browser.execute_script('return arguments[0].contains(arguments[1])', sidebar, toggle))
        self.assertEqual(toggle.get_property('textContent').strip(), '')
        self.assertTrue(toggle.find_elements(By.TAG_NAME, 'svg'))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.site-header [data-sidebar-toggle]'))
        content = self.get('.sidebar-content')
        self.assertNotIn('文档目录', content.text)
        branch = self.get('[data-nav-tree=files] details[data-path=published]')
        self.assertTrue(branch.get_property('open'))
        browser.execute_script('window.originalSidebar=arguments[0];arguments[0].scrollTop=100', sidebar)
        scroll = sidebar.get_property('scrollTop')
        self.assertGreater(scroll, 0)
        self.get('.workspace > .toolbar [data-directory=""]').click()
        self.assertEqual(sidebar.get_property('scrollTop'), 0)
        self.assertEqual(browser.current_url, self.base + path)
        self.assertEqual(browser.switch_to.active_element, toggle)
        browser.execute_script('arguments[0].scrollTop=arguments[1]', sidebar, scroll)
        original_width = self.get('.main').rect['width']
        toggle.click()
        self.wait.until(lambda _: self.get('[data-sidebar-toggle]').get_attribute('aria-expanded') == 'false' and not content.is_displayed())
        self.assertTrue(sidebar.is_displayed())
        self.assertGreater(sidebar.rect['width'], 20)
        self.assertLessEqual(sidebar.rect['width'], 48)
        self.assertTrue(browser.execute_script('const s=arguments[0].getBoundingClientRect(),b=arguments[1].getBoundingClientRect(),padding=parseFloat(getComputedStyle(arguments[0]).paddingTop);return b.top >= s.top && b.top-s.top <= padding+2', sidebar, toggle))
        self.assertGreater(self.get('.main').rect['width'], original_width + 200)
        self.assertTrue(self.get('[data-sidebar-toggle]').is_displayed())
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-controls'), content.get_attribute('id'))
        self.assertTrue(content.get_property('inert'))
        self.assertFalse(sidebar.get_property('inert'))
        browser.execute_cdp_cmd('Network.enable', {})
        browser.execute_cdp_cmd('Network.setBlockedURLs', {'urls': ['*/documents/navigation']})
        browser.execute_script('arguments[0].scrollTop=0;window.dispatchEvent(new CustomEvent("wiki:directories-changed", {detail:{files:true}}))', sidebar)
        status = self.wait.until(lambda _: self.get('.sidebar [role=status]'))
        self.assertTrue(browser.execute_script('return arguments[0].contains(arguments[1])', content, status))
        self.assertFalse(status.is_displayed())
        self.assertTrue(self.get('[data-sidebar-toggle]').is_displayed())
        browser.execute_cdp_cmd('Network.setBlockedURLs', {'urls': []})
        browser.execute_script('arguments[0].scrollTop=arguments[1]', sidebar, scroll)
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: content.is_displayed() and self.get('[data-sidebar-toggle]').get_attribute('aria-expanded') == 'true')
        self.assertTrue(browser.execute_script('return originalSidebar === document.querySelector(".sidebar")'))
        self.assertTrue(branch.get_property('open'))
        self.assertAlmostEqual(sidebar.get_property('scrollTop'), scroll, delta=1)
        browser.execute_script('arguments[0].scrollTop=arguments[0].scrollHeight', sidebar)
        bottom_scroll = sidebar.get_property('scrollTop')
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: not content.is_displayed())
        self.assertTrue(self.get('[data-sidebar-toggle]').is_displayed())
        self.assertTrue(browser.execute_script('const s=arguments[0].getBoundingClientRect(),b=arguments[1].getBoundingClientRect();return b.top>=s.top && b.bottom<=s.bottom', sidebar, self.get('[data-sidebar-toggle]')))
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: content.is_displayed())
        self.assertAlmostEqual(sidebar.get_property('scrollTop'), bottom_scroll, delta=1)
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: not content.is_displayed())
        browser.execute_script('window.wikiWorkspaceNavigation.open("/draftnote/note?id=plain")')
        self.wait.until(lambda _: '/draftnote/note?id=plain' in browser.current_url and browser.find_elements(By.CSS_SELECTOR, '[data-note-delete]'))
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        self.assertTrue(browser.execute_script('return originalSidebar === document.querySelector(".sidebar")'))
        browser.back()
        self.wait.until(lambda _: path in browser.current_url)
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        browser.refresh()
        self.wait.until(lambda _: self.get('[data-sidebar-toggle]').is_displayed())
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        browser.get(self.base + '/browse')
        self.wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, '.directory-current'))
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        self.assertTrue(self.get('.sidebar').is_displayed())
        self.assertFalse(self.get('.sidebar-content').is_displayed())
        browser.get(self.base + path)
        self.get('.main [data-directory="published"]').click()
        self.wait.until(lambda _: self.get('.sidebar-content').is_displayed())
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'true')
        self.assertTrue(self.get('[data-nav-tree=files] details[data-path=published]').get_property('open'))
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: not self.get('.sidebar-content').is_displayed())

        browser.execute_script('sessionStorage.clear()')
        browser.set_window_size(390, 844)
        browser.get(self.base + '/browse')
        self.wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, '.directory-current'))
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        self.assertTrue(self.get('.sidebar').is_displayed())
        self.assertFalse(self.get('.sidebar-content').is_displayed())
        browser.get(self.base + path)
        self.wait.until(lambda _: self.get('[data-sidebar-toggle]').is_displayed())
        sidebar = self.get('.sidebar')
        content = self.get('.sidebar-content')
        self.assertEqual(self.get('[data-sidebar-toggle]').get_attribute('aria-expanded'), 'false')
        self.assertTrue(sidebar.is_displayed())
        self.assertFalse(content.is_displayed())
        self.assertLessEqual(sidebar.rect['width'], 48)
        self.assertTrue(browser.execute_script('return document.documentElement.scrollWidth <= innerWidth'))
        width = self.get('.main').rect['width']
        self.get('[data-sidebar-toggle]').click()
        self.wait.until(lambda _: content.is_displayed())
        left, right, top, header_bottom = browser.execute_script('const r=arguments[0].getBoundingClientRect();return [r.left,r.right,r.top,document.querySelector(".site-header").getBoundingClientRect().bottom]', sidebar)
        self.assertGreaterEqual(left, 0)
        self.assertLessEqual(right, 390)
        self.assertGreaterEqual(top, header_bottom)
        self.assertAlmostEqual(self.get('.main').rect['width'], width, delta=1)
        browser.refresh()
        self.wait.until(lambda _: self.get('[data-sidebar-toggle]').is_displayed())
        sidebar = self.get('.sidebar')
        content = self.get('.sidebar-content')
        self.assertTrue(content.is_displayed())
        top, header_bottom = browser.execute_script('return [arguments[0].getBoundingClientRect().top, document.querySelector(".site-header").getBoundingClientRect().bottom]', sidebar)
        self.assertGreaterEqual(top, header_bottom)
        top, header_bottom = browser.execute_async_script('''
            const done=arguments[0];
            fetch(location.href).then(response => response.text()).then(html => {
                const page=new DOMParser().parseFromString(html, 'text/html');
                document.querySelector('.header-inner').replaceWith(document.importNode(page.querySelector('.header-inner'), true));
                window.dispatchEvent(new CustomEvent('wiki:navigated', {detail:{selection:null}}));
                done([document.querySelector('.sidebar').getBoundingClientRect().top, document.querySelector('.site-header').getBoundingClientRect().bottom]);
            }, error => done(error.message));
        ''')
        self.assertAlmostEqual(top - header_bottom, 12, delta=1)
        browser.execute_script('window.wikiWorkspaceNavigation.open("/draftnote/note?id=plain")')
        self.wait.until(lambda _: '/draftnote/note?id=plain' in browser.current_url and browser.find_elements(By.CSS_SELECTOR, '[data-note-delete]'))
        self.assertTrue(content.is_displayed())
        top, header_bottom = browser.execute_script('return [arguments[0].getBoundingClientRect().top, document.querySelector(".site-header").getBoundingClientRect().bottom]', sidebar)
        self.assertGreaterEqual(top, header_bottom)
        self.get('[data-sidebar-toggle]').send_keys(Keys.ENTER)
        self.wait.until(lambda _: not content.is_displayed())
        self.assertTrue(sidebar.is_displayed())
        self.assertLessEqual(sidebar.rect['width'], 48)
        browser.execute_script('arguments[0].querySelector("summary").focus()', content)
        self.assertFalse(browser.execute_script('return arguments[0].contains(document.activeElement)', content))
        self.assertEqual(self.get('[data-sidebar-toggle]').get_property('textContent').strip(), '')
        browser.get(self.base + '/settings')
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '[data-sidebar-toggle]'))
        repository = self.get('#repo_url').get_property('value')
        browser.get(self.base + path)
        self.assertTrue(browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree=draftnote]'))
        browser.execute_script('window.savedFileTree=document.querySelector("[data-nav-tree=files]")')

        def configure(url):
            result = browser.execute_async_script('''
                const done=arguments[1];
                fetch('/draftnote/config', {method:'POST', body:new URLSearchParams({repo_url:arguments[0], branch:'draftnote', username:'fixture'})})
                    .then(response => done(response.status), error => done(error.message));
            ''', url)
            self.assertEqual(result, 200)

        configure('')
        browser.execute_script('window.wikiWorkspaceNavigation.open("/view?p=published/navigation-example.html")')
        self.wait.until(lambda _: 'navigation-example.html' in browser.current_url)
        self.assertTrue(browser.find_elements(By.CSS_SELECTOR, '.main [data-nav-tree=draftnote]'))
        self.assertFalse(browser.find_elements(By.CSS_SELECTOR, '.sidebar [data-nav-tree=draftnote]'))
        self.assertTrue(browser.execute_script('return savedFileTree === document.querySelector("[data-nav-tree=files]")'))
        configure(repository)
        browser.execute_script('window.wikiWorkspaceNavigation.open(arguments[0])', path)
        self.wait.until(lambda _: path in browser.current_url)
        self.assertTrue(browser.find_elements(By.CSS_SELECTOR, '[data-nav-tree=draftnote]'))
        self.assertTrue(browser.execute_script('return savedFileTree === document.querySelector("[data-nav-tree=files]")'))

    def test_preview_switches_in_place(self):
        self.edit()
        source = self.get('[name=body]').get_property('value')
        toggle_width = self.get('#draftnote-preview-toggle').rect['width']
        self.get('#draftnote-preview-toggle').click()
        preview = self.get('#draftnote-editor-preview')
        self.wait.until(lambda _: preview.is_displayed())
        visible_top, viewport = self.browser.execute_script('return [arguments[0].getBoundingClientRect().top, innerHeight]', preview)
        self.assertLess(visible_top, viewport - 80, f'preview is below the viewport: top={visible_top}, viewport={viewport}')
        self.assertFalse(self.get('#draftnote-editor').is_displayed(), 'preview should replace the editor, not append below it')
        self.assertEqual(self.get('#draftnote-preview-toggle').text, '编辑')
        self.assertEqual(self.get('#draftnote-preview-toggle').rect['width'], toggle_width)
        frame = self.wait.until(lambda _: self.get('#draftnote-editor-preview iframe'))
        self.browser.switch_to.frame(frame)
        self.wait.until(lambda _: self.browser.find_elements(By.TAG_NAME, 'svg'))
        self.assertIn('开始', self.get('body').text)
        self.browser.switch_to.default_content()
        self.get('#draftnote-preview-toggle').click()
        self.assertFalse(preview.is_displayed())
        self.assertTrue(self.get('#draftnote-editor').is_displayed())
        self.assertEqual(self.get('[name=body]').get_property('value'), source)

    def test_actions_grouped_at_top_and_clean_cancel(self):
        for width in [1440, 390]:
            self.browser.set_window_size(width, 900)
            self.browser.get(self.base + '/draftnote/note?id=plain')
            self.wait.until(lambda _: self.get('[data-note-delete]').is_enabled())
            self.assertEqual(len(self.browser.find_elements(By.CSS_SELECTOR, '.main h1')), 1)
            self.assertEqual(self.get('[data-draftnote-render] h1').text, '未分类笔记')
            self.assertFalse(self.browser.find_elements(By.CSS_SELECTOR, '.document-heading h1'))
            actions = self.get('.document-heading .document-actions')
            self.assertIn('编辑笔记', actions.text)
            self.assertIn('发布', actions.text)
            self.assertIn('删除笔记', actions.text)
            reference_positions = self.browser.execute_script('return [...arguments[0].querySelectorAll(":scope > button,:scope > a")].map(e => e.getBoundingClientRect().toJSON())', actions)
            edit = actions.find_element(By.LINK_TEXT, '编辑笔记')
            self.assertIn('button', edit.get_attribute('class').split())
            self.assertLessEqual(edit.rect['height'], 28)
            edit.click()
            self.wait.until(lambda _: self.browser.find_elements(By.CSS_SELECTOR, '#draftnote-editor .cm-content'))
            self.assertNotIn('每次保存都会提交并推送 Git', self.get('.main').text)
            self.assertFalse(self.browser.find_elements(By.CSS_SELECTOR, '#draftnote-edit #tag-input, #draftnote-edit #tag-chips, #draftnote-edit label'))
            self.assertEqual(self.get('#draftnote-body').get_attribute('aria-label'), '笔记正文')
            self.assertFalse(self.browser.find_elements(By.CSS_SELECTOR, '#draftnote-edit .document-heading h1'))
            actions = self.get('.document-heading .document-actions')
            breadcrumb = self.get('#draftnote-edit .document-heading .breadcrumbs')
            self.assertIn('阅读当前笔记', breadcrumb.text)
            for control, reference in zip(actions.find_elements(By.CSS_SELECTOR, ':scope > button,:scope > a'), reference_positions):
                self.assertEqual(control.rect['height'], 26)
                self.assertEqual(control.value_of_css_property('font-size'), '12px')
                self.assertAlmostEqual(control.rect['y'], reference['y'], delta=1)
                actual, natural = self.browser.execute_script('var e=arguments[0],s=getComputedStyle(e),r=document.createRange();r.selectNodeContents(e);return [e.getBoundingClientRect().width,r.getBoundingClientRect().width+parseFloat(s.paddingLeft)+parseFloat(s.paddingRight)+parseFloat(s.borderLeftWidth)+parseFloat(s.borderRightWidth)]', control)
                self.assertAlmostEqual(actual, natural, delta=0.1)
            controls = actions.find_elements(By.CSS_SELECTOR, ':scope > button,:scope > a')
            positions = self.browser.execute_script('return arguments[0].map(e => e.getBoundingClientRect().toJSON())', controls)
            self.assertAlmostEqual(positions[-1]['right'], reference_positions[-1]['right'], delta=0.1)
            for index in [1, 2]:
                current_gap = positions[index]['left'] - positions[index-1]['right']
                original_gap = reference_positions[index]['left'] - reference_positions[index-1]['right']
                self.assertAlmostEqual(current_gap, original_gap, delta=0.1)
            self.assertIn('保存', actions.text)
            self.assertIn('预览', actions.text)
            self.assertIn('取消', actions.text)
            self.assertEqual([control.get_attribute('id') for control in actions.find_elements(By.CSS_SELECTOR, ':scope > button,:scope > a')], ['draftnote-preview-toggle', 'draftnote-save', 'draftnote-cancel'])
            ActionChains(self.browser).move_to_element(self.get('.brand')).perform()
            self.assertEqual(Color.from_string(self.get('#draftnote-preview-toggle').value_of_css_property('background-color')).hex, '#15803d')
            self.assertEqual(Color.from_string(self.get('#draftnote-save').value_of_css_property('background-color')).hex, '#2459bc')
            self.assertEqual(Color.from_string(self.get('#draftnote-cancel').value_of_css_property('background-color')).hex, '#b91c1c')
            self.assertEqual(Color.from_string(self.get('#draftnote-preview-toggle').value_of_css_property('color')).hex, '#ffffff')
            self.assertEqual(Color.from_string(self.get('#draftnote-cancel').value_of_css_property('color')).hex, '#ffffff')
            self.assertTrue(self.browser.execute_script('return document.documentElement.scrollWidth <= innerWidth'))
            self.get('#draftnote-cancel').click()
            self.wait.until(lambda _: '/draftnote/note?id=plain' in self.browser.current_url)
            self.assertFalse(self.browser.find_elements(By.ID, 'draftnote-edit'))

    def test_cancel_confirms_discard_and_does_not_save(self):
        self.edit('plain')
        original = self.get('[name=body]').get_property('value')
        editor = self.get('#draftnote-editor .cm-content')
        editor.click()
        editor.send_keys(Keys.CONTROL, 'a')
        editor.send_keys('# UNSAVED-CANCEL\n\n不要保存')
        self.get('#draftnote-preview-toggle').click()
        self.wait.until(lambda _: 'UNSAVED-CANCEL' in self.get('#draftnote-editor-preview').text)
        self.get('#draftnote-cancel').click()
        alert = self.wait.until(conditions.alert_is_present())
        self.assertIn('未保存', alert.text)
        alert.dismiss()
        self.assertIn('/draftnote/edit?id=plain', self.browser.current_url)
        self.assertIn('UNSAVED-CANCEL', self.get('[name=body]').get_property('value'))
        self.assertTrue(self.get('#draftnote-editor-preview').is_displayed())
        self.get('#draftnote-cancel').click()
        self.wait.until(conditions.alert_is_present()).accept()
        self.wait.until(lambda _: '/draftnote/note?id=plain' in self.browser.current_url)
        self.wait.until(lambda _: self.browser.find_elements(By.CSS_SELECTOR, '[data-draftnote-render]'))
        self.assertNotIn('UNSAVED-CANCEL', self.get('[data-draftnote-render]').text)
        self.edit('plain')
        self.assertEqual(self.get('[name=body]').get_property('value'), original)

    def test_formal_heading_has_compact_body_gap(self):
        self.browser.get(self.base + '/view?p=published/read-only.md')
        gap = self.browser.execute_script('return document.querySelector(".wiki-body").firstElementChild.getBoundingClientRect().top-document.querySelector(".document-heading").getBoundingClientRect().bottom')
        self.assertGreaterEqual(gap, 0)
        self.assertLessEqual(gap, 16, f'excessive title/body gap: {gap}px')

    def test_compact_reading_header_and_relevant_metadata(self):
        for width in [1440, 390]:
            self.browser.set_window_size(width, 900)
            self.browser.get(self.base + '/draftnote/note?id=tagged')
            self.wait.until(lambda _: self.get('[data-note-delete]').is_enabled())
            text = self.get('.main').text
            self.assertNotIn('2026-09-01T00:00:00Z', text)
            self.assertNotIn('plaintext', text)
            self.assertFalse(self.browser.find_elements(By.CSS_SELECTOR, '.main > .draftnote-tags'))
            header = self.get('.document-heading')
            breadcrumb = header.find_element(By.CSS_SELECTOR, '.breadcrumbs')
            tags = header.find_element(By.CSS_SELECTOR, '#draftnote-tags')
            self.assertFalse(tags.find_element(By.TAG_NAME, 'fieldset').get_property('disabled'))
            self.assertLessEqual(tags.rect['height'], 28)
            self.assertEqual([pill.text.split('×')[0].strip() for pill in tags.find_elements(By.CLASS_NAME, 'tag-pill')], ['医案/温病', '常用'])
            actions = header.find_element(By.CSS_SELECTOR, '.document-actions')
            self.assertIn('Draftnote 临时笔记', breadcrumb.text)
            self.assertIn('历史版本', breadcrumb.text)
            edit = actions.find_element(By.LINK_TEXT, '编辑笔记')
            publish = actions.find_element(By.CSS_SELECTOR, '[data-transfer-kind=publish]')
            delete = actions.find_element(By.CSS_SELECTOR, '[data-note-delete]')
            for button in [edit, publish, delete]:
                self.assertLessEqual(button.rect['height'], 28)
                self.assertGreaterEqual(button.rect['height'], 24)
            center = lambda element: element.rect['y'] + element.rect['height'] / 2
            self.assertLess(abs(center(tags) - center(breadcrumb)), 1)
            if width > 760:
                self.assertLess(abs(center(edit) - center(breadcrumb)), 1)
            self.assertLess(abs(center(publish) - center(edit)), 1)
            self.assertLess(abs(center(delete) - center(edit)), 1)
            regular_gap = publish.rect['x'] - edit.rect['x'] - edit.rect['width']
            delete_gap = delete.rect['x'] - publish.rect['x'] - publish.rect['width']
            self.assertGreaterEqual(delete_gap, regular_gap + 12)
            self.assertTrue(self.browser.execute_script('return document.documentElement.scrollWidth <= innerWidth'))


if __name__ == '__main__':
    unittest.main(verbosity=2)
