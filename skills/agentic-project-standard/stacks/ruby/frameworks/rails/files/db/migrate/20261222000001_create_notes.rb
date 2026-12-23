# frozen_string_literal: true

class CreateNotes < ActiveRecord::Migration[8.1]
  def change
    create_table :notes do |t|
      t.text :body, null: false
      t.timestamps
    end
    add_check_constraint :notes, "length(body) BETWEEN 1 AND 2000", name: "notes_body_length"
  end
end
