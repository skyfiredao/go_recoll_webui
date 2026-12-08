"""Inline tags and always-clickable save against an isolated authenticated Git fixture."""
import os

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.common.keys import Keys
from selenium.webdriver.support.ui import WebDriverWait

options = webdriver.ChromeOptions()
for arg in ['--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--window-size=1440,1000']:
    options.add_argument(arg)
browser = webdriver.Chrome(options=options)
wait = WebDriverWait(browser, 30)
base = os.environ['BASE_URL']


def get(selector):
    return browser.find_element(By.CSS_SELECTOR, selector)


def tag_base():
    return get('#draftnote-tags [name=base]').get_property('value')


try:
    browser.get(base + '/draftnote/note?id=tagged')
    wait.until(lambda _: get('#draftnote-tags #tag-input').is_enabled())
    assert not browser.find_elements(By.CSS_SELECTOR, '.main > .draftnote-tags,.cm-editor')
    assert get('.draftnote-reading-header #draftnote-tags').is_displayed()
    browser.execute_script('window.savedSidebar=document.querySelector(".sidebar");window.savedFiles=document.querySelector("[data-nav-tree=files]")')
    original_body = get('[data-draftnote-render]').text
    previous = tag_base()
    get('#tag-input').send_keys('快捷标签', Keys.ENTER)
    wait.until(lambda _: tag_base() != previous and get('#draftnote-tags').get_attribute('aria-busy') == 'false')
    assert get('[data-note-delete]').get_attribute('data-note-base') == tag_base()
    wait.until(lambda _: browser.find_elements(By.CSS_SELECTOR, 'details[data-tag="快捷标签"]'))
    previous = tag_base()
    get('button[aria-label="删除标签 常用"]').click()
    wait.until(lambda _: tag_base() != previous and get('#draftnote-tags').get_attribute('aria-busy') == 'false')
    assert [pill.text.split('×')[0].strip() for pill in browser.find_elements(By.CSS_SELECTOR, '#tag-chips .tag-pill')] == ['医案/温病', '快捷标签']
    assert get('[data-draftnote-render]').text == original_body
    assert get('#draftnote-tags-status').get_attribute('hidden')
    assert browser.execute_script('return savedSidebar===document.querySelector(".sidebar") && savedFiles===document.querySelector("[data-nav-tree=files]")')
    browser.refresh()
    wait.until(lambda _: get('#tag-input').is_enabled())
    assert [pill.text.split('×')[0].strip() for pill in browser.find_elements(By.CSS_SELECTOR, '#tag-chips .tag-pill')] == ['医案/温病', '快捷标签']
    browser.set_window_size(390, 844)
    assert browser.execute_script('return document.documentElement.scrollWidth <= innerWidth')
    browser.get(base + '/draftnote/edit?id=plain')
    wait.until(lambda _: get('#draftnote-save').is_enabled())
    original = get('[name=body]').get_property('value')
    for attempt in range(2):
        if attempt:
            browser.get(base + '/draftnote/edit?id=plain')
            wait.until(lambda _: get('#draftnote-save').is_enabled())
        assert get('[name=body]').get_property('value') == original
        get('#draftnote-save').click()
        wait.until(lambda _: '/draftnote/note?id=plain' in browser.current_url and not browser.find_elements(By.ID, 'draftnote-edit'))
        assert '未分类笔记' in get('[data-draftnote-render]').text
    print('PASS: inline tags auto-push and persist; body unchanged, delete version updated, stable sidebar/mobile layout; unchanged editor saves and exits to reading on both attempts')
except Exception:
    print('URL:', browser.current_url)
    print('TAG STATUS:', browser.execute_script('return document.querySelector("#draftnote-tags-status")?.textContent'))
    print('EDITOR STATUS:', browser.execute_script('return document.querySelector("#draftnote-save-status")?.textContent'))
    print('BROWSER:', browser.get_log('browser'))
    raise
finally:
    browser.quit()
